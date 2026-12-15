/*
 * This Source Code Form is subject to the terms of the Mozilla Public
 * License, v. 2.0. If a copy of the MPL was not distributed with this
 * file, You can obtain one at https://mozilla.org/MPL/2.0/.
 */

package engine

import (
	"context"
	"crypto/x509"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/thunder-id/thunderid/pkg/thunderidengine/common"
	engineconfig "github.com/thunder-id/thunderid/pkg/thunderidengine/config"
	"github.com/thunder-id/thunderid/pkg/thunderidengine/providers"

	"github.com/mosip/esignet/internal/config"
	"github.com/mosip/esignet/internal/engine/shared"
	applog "github.com/mosip/esignet/internal/log"
	"github.com/mosip/esignet/internal/verifierclientconfig"
	vcdb "github.com/mosip/esignet/internal/verifierclientconfig/db"
)

// verifierClientConfigCacheNamespace isolates cached verifier_client_config rows in the shared
// runtime store.
const verifierClientConfigCacheNamespace providers.RuntimeStoreNamespace = "verifier:client:config"

// verifierCredentialFormatSDJWT is the credential format supported by this provider.
const verifierCredentialFormatSDJWT = "dc+sd-jwt"

// verifierClientConfigProvider implements providers.VCVerifierClientConfigProvider on top of the
// verifier_client_config table and the trusted issuer CA files in VPConfig.TrustedIssuers.Dir.
//
// One row describes how eSignet, acting as the OpenID4VP verifier, talks to one wallet; the
// OpenID4VP flow node's presentation_definition_id names the row id. Thunder calls the provider on
// every OpenID4VP step of a login (initiate, request-object fetch, response submission), so the
// row is cached in the shared runtime store: every replica then serves the same configuration for
// the lifetime of a login. CA certificates are cached per process by the TrustedIssuerResolver.
type verifierClientConfigProvider struct {
	q                        vcdb.Querier
	issuers                  verifierclientconfig.TrustedIssuerResolver
	cache                    providers.RuntimeStoreProvider
	cacheTTLSecs             int64
	enforceKeyBindingDefault bool
}

// NewVerifierClientConfigProvider initializes the provider and the trusted issuer CA files once.
// The returned anchor entries initialize Thunder's global trust store. cache may be nil.
func NewVerifierClientConfigProvider(conn *sqlx.DB, cache providers.RuntimeStoreProvider,
	cfg *config.AppConfig) (providers.VCVerifierClientConfigProvider, []engineconfig.TrustedAnchorEntry, error) {
	dir := cfg.VPConfig.TrustedIssuers.Dir
	issuers, anchors, err := verifierclientconfig.InitializeTrustedIssuerStore(dir,
		time.Duration(cfg.VPConfig.TrustedIssuers.CacheTTLSecs)*time.Second)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			return nil, nil, fmt.Errorf("initialize trusted issuer CA store: %w", err)
		}
		applog.GetLogger().Warn(context.Background(), "trusted issuer CA directory not found; "+
			"wallet logins that enforce trusted issuers will be rejected", applog.String("dir", dir))
		anchors = nil
	} else {
		if len(anchors) == 0 {
			applog.GetLogger().Warn(context.Background(), "no trusted issuer CA files found; "+
				"wallet logins that enforce trusted issuers will be rejected", applog.String("dir", dir))
		}
		applog.GetLogger().Info(context.Background(), "trusted issuer CA files loaded",
			applog.String("dir", dir), applog.Int("count", len(anchors)))
	}

	provider := NewVerifierClientConfigProviderWithQuerier(
		vcdb.New(conn, conn.DriverName()), issuers, cache, cfg)
	return provider, anchors, nil
}

// NewVerifierClientConfigProviderWithQuerier is NewVerifierClientConfigProvider over an existing
// vcdb.Querier and trusted issuer resolver instead of a database connection and CA directory.
func NewVerifierClientConfigProviderWithQuerier(q vcdb.Querier, issuers verifierclientconfig.TrustedIssuerResolver,
	cache providers.RuntimeStoreProvider, cfg *config.AppConfig) providers.VCVerifierClientConfigProvider {
	return &verifierClientConfigProvider{
		q:            q,
		issuers:      issuers,
		cache:        cache,
		cacheTTLSecs: cfg.VPConfig.VerifierClientConfigCacheTTLSecs,
		// A row that does not override enforce_key_binding follows the engine's setting, so the
		// DCQL require_cryptographic_holder_binding matches what the engine will enforce.
		enforceKeyBindingDefault: config.GetEngineOpenID4VPConfig(cfg).EnforceKeyBindingEnabled(),
	}
}

// GetVCVerifierClientConfigByID implements providers.VCVerifierClientConfigProvider. An unknown or
// inactive verifierID is a client error; a misconfigured row, a missing or invalid trusted issuer CA
// file, or a database failure is a server error.
func (p *verifierClientConfigProvider) GetVCVerifierClientConfigByID(ctx context.Context, verifierID string) (
	*providers.VCVerifierClientConfig, *common.ServiceError) {
	if strings.TrimSpace(verifierID) == "" {
		return nil, shared.VerifierClientConfigNotFoundError
	}

	row, err := p.getActiveRow(ctx, verifierID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			applog.GetLogger().Warn(ctx, "verifier client config not found or inactive",
				applog.String("verifier_id", verifierID))
			return nil, shared.VerifierClientConfigNotFoundError
		}
		applog.GetLogger().Error(ctx, "failed to load verifier client config",
			applog.String("verifier_id", verifierID), applog.Error(err))
		return nil, shared.VerifierClientConfigInvalidError
	}

	cfg, err := p.toConfig(ctx, row)
	if err != nil {
		applog.GetLogger().Error(ctx, "invalid verifier client config",
			applog.String("verifier_id", verifierID), applog.Error(err))
		return nil, shared.VerifierClientConfigInvalidError
	}
	return cfg, nil
}

// toConfig converts a verifier_client_config row into Thunder's verifier client config.
func (p *verifierClientConfigProvider) toConfig(ctx context.Context, row vcdb.VerifierClientConfig) (
	*providers.VCVerifierClientConfig, error) {
	parsed, err := parseVerifierClientConfig(row)
	if err != nil {
		return nil, err
	}

	// With trusted-issuer enforcement off and no CA listed, any issuer is accepted and the DCQL
	// carries no trusted_authorities. Listed CAs are always resolved, so a missing or invalid file
	// still fails closed.
	var anchors map[string]*x509.Certificate
	if len(parsed.trustedIssuers) > 0 {
		if anchors, err = p.issuers.Resolve(ctx, parsed.trustedIssuers); err != nil {
			return nil, err
		}
	}

	requireHolderBinding := p.enforceKeyBindingDefault
	if parsed.additional.EnforceKeyBinding != nil {
		requireHolderBinding = *parsed.additional.EnforceKeyBinding
	}
	enforceTrustedIssuer := parsed.enforceTrustedIssuer

	return &providers.VCVerifierClientConfig{
		VerifierID: row.ID,
		DCQL: buildVerifierDCQL(row.ID, row.CredentialFormat, parsed.credentialMeta, parsed.individualIDPath, anchors,
			requireHolderBinding),
		// The individual-ID claim is mandatory: a presentation that omits it is rejected.
		ClaimsOptional:       false,
		TrustedAuthorities:   anchors,
		EnforceTrustedIssuer: &enforceTrustedIssuer,
		ClientIDScheme:       parsed.clientIDScheme,
		ClientID:             row.ClientID.String,
		SubjectClaim:         row.IndividualIDClaim,
		ClaimMappings:        parsed.claimMappings,
		WalletURI:            row.WalletURI.String,
		ResponseMode:         parsed.responseMode,
		EnforceKeyBinding:    parsed.additional.EnforceKeyBinding,
	}, nil
}

// buildVerifierDCQL builds one credential query from validated format-specific metadata. anchors
// is keyed by base64url SubjectKeyId; sorting the keys keeps the request object deterministic.
func buildVerifierDCQL(
	verifierID, credentialFormat string, credentialMeta *providers.DCQLMeta, individualIDPath []interface{},
	anchors map[string]*x509.Certificate, requireHolderBinding bool,
) providers.DCQLQuery {
	credential := providers.DCQLCredentialQuery{
		ID:                                verifierID,
		Format:                            credentialFormat,
		Meta:                              credentialMeta,
		Claims:                            []providers.DCQLClaimsQuery{{Path: individualIDPath}},
		RequireCryptographicHolderBinding: &requireHolderBinding,
	}
	if len(anchors) > 0 {
		credential.TrustedAuthorities = []providers.DCQLTrustedAuthority{
			{Type: "aki", Values: slices.Sorted(maps.Keys(anchors))},
		}
	}
	return providers.DCQLQuery{Credentials: []providers.DCQLCredentialQuery{credential}}
}

// claimPathToSegments converts the configured dotted claim path into DCQL path segments.
func claimPathToSegments(path string) ([]interface{}, error) {
	if strings.TrimSpace(path) == "" {
		return nil, fmt.Errorf("empty claim path")
	}
	parts := strings.Split(path, ".")
	segments := make([]interface{}, 0, len(parts))
	for _, part := range parts {
		if part == "" {
			return nil, fmt.Errorf("malformed claim path %q", path)
		}
		segments = append(segments, part)
	}
	return segments, nil
}

// verifierAdditionalConfig is the parsed verifier_client_config.additional_config JSON. Each field
// is optional; unknown keys are ignored so new settings need no schema change.
type verifierAdditionalConfig struct {
	// EnforceTrustedIssuer requires the credential issuer's x5c chain to end at one of the row's
	// trusted issuer CAs. nil means true: eSignet enforces it unless a row explicitly opts out
	// (Thunder's own engine default is false).
	EnforceTrustedIssuer *bool `json:"enforce_trusted_issuer,omitempty"`
	// EnforceKeyBinding requires a holder key-binding proof. nil means the engine setting.
	EnforceKeyBinding *bool `json:"enforce_key_binding,omitempty"`
}

var supportedVerifierClientIDSchemes = map[providers.ClientIDScheme]bool{
	providers.ClientIDSchemePreRegistered: true,
	providers.ClientIDSchemeX509SanDNS:    true,
	providers.ClientIDSchemeX509Hash:      true,
	providers.ClientIDSchemeRedirectURI:   true,
}

var supportedVerifierResponseModes = map[providers.ResponseMode]bool{
	providers.ResponseModeDirectPost:    true,
	providers.ResponseModeDirectPostJWT: true,
}

// parsedVerifierClientConfig holds the validated, decoded values of a verifier_client_config row
// that do not depend on the trusted issuer CA files.
type parsedVerifierClientConfig struct {
	clientIDScheme       providers.ClientIDScheme
	responseMode         providers.ResponseMode
	credentialMeta       *providers.DCQLMeta
	individualIDPath     []interface{}
	trustedIssuers       []string
	claimMappings        map[string]string
	additional           verifierAdditionalConfig
	enforceTrustedIssuer bool
}

// parseVerifierClientConfig validates row and decodes its JSON columns. The schema enforces required
// fields; protocol-specific values and conditional requirements are validated here when read.
func parseVerifierClientConfig(row vcdb.VerifierClientConfig) (parsedVerifierClientConfig, error) {
	var p parsedVerifierClientConfig

	credentialMeta, err := parseVerifierCredentialMeta(row.CredentialFormat, row.CredentialType)
	if err != nil {
		return p, err
	}
	p.credentialMeta = credentialMeta

	path, err := claimPathToSegments(row.IndividualIDClaim)
	if err != nil {
		return p, fmt.Errorf("individual_id_claim: %w", err)
	}
	p.individualIDPath = path

	if strings.TrimSpace(row.ClientIDScheme) == "" {
		return p, fmt.Errorf("client_id_scheme is empty")
	}
	p.clientIDScheme = providers.ClientIDScheme(row.ClientIDScheme)
	if !supportedVerifierClientIDSchemes[p.clientIDScheme] {
		return p, fmt.Errorf("unsupported client_id_scheme %q", p.clientIDScheme)
	}
	if p.clientIDScheme == providers.ClientIDSchemePreRegistered &&
		(!row.ClientID.Valid || strings.TrimSpace(row.ClientID.String) == "") {
		return p, fmt.Errorf("client_id is required for the %q client_id_scheme", p.clientIDScheme)
	}

	if strings.TrimSpace(row.ResponseMode) == "" {
		return p, fmt.Errorf("response_mode is empty")
	}
	p.responseMode = providers.ResponseMode(row.ResponseMode)
	if !supportedVerifierResponseModes[p.responseMode] {
		return p, fmt.Errorf("unsupported response_mode %q", p.responseMode)
	}

	if row.ClaimMappings.Valid && strings.TrimSpace(row.ClaimMappings.String) != "" {
		if err := json.Unmarshal([]byte(row.ClaimMappings.String), &p.claimMappings); err != nil {
			return p, fmt.Errorf("claim_mappings is not a JSON object of strings: %w", err)
		}
	}

	if row.AdditionalConfig.Valid && strings.TrimSpace(row.AdditionalConfig.String) != "" {
		if err := json.Unmarshal([]byte(row.AdditionalConfig.String), &p.additional); err != nil {
			return p, fmt.Errorf("additional_config is not valid JSON: %w", err)
		}
	}
	p.enforceTrustedIssuer = p.additional.EnforceTrustedIssuer == nil || *p.additional.EnforceTrustedIssuer

	if err := json.Unmarshal([]byte(row.TrustedIssuers), &p.trustedIssuers); err != nil {
		return p, fmt.Errorf("trusted_issuers is not a JSON array of strings: %w", err)
	}
	if len(p.trustedIssuers) == 0 && p.enforceTrustedIssuer {
		return p, fmt.Errorf("trusted_issuers is empty while enforce_trusted_issuer is on")
	}
	return p, nil
}

// parseVerifierCredentialMeta validates the credential format and builds its DCQL metadata.
func parseVerifierCredentialMeta(credentialFormat, credentialType string) (*providers.DCQLMeta, error) {
	if strings.TrimSpace(credentialType) == "" {
		return nil, fmt.Errorf("credential_type is empty")
	}
	switch credentialFormat {
	case verifierCredentialFormatSDJWT:
		return &providers.DCQLMeta{VCTValues: []string{credentialType}}, nil
	default:
		return nil, fmt.Errorf("unsupported credential_format %q (only %q is supported)",
			credentialFormat, verifierCredentialFormatSDJWT)
	}
}

// getActiveRow returns the active row for id from the cache, falling back to the database and
// populating the cache on a miss. Only found rows are cached, so a newly inserted or re-activated
// wallet is visible immediately.
func (p *verifierClientConfigProvider) getActiveRow(ctx context.Context, id string) (
	vcdb.VerifierClientConfig, error) {
	if row, ok := p.getCachedRow(ctx, id); ok {
		return row, nil
	}
	row, err := p.q.GetActiveVerifierClientConfig(ctx, id)
	if err != nil {
		return vcdb.VerifierClientConfig{}, err
	}
	p.cacheRow(ctx, id, row)
	return row, nil
}

// getCachedRow returns the cached row for id, if present. Cache errors are logged and treated as a
// miss: the database remains the source of truth.
func (p *verifierClientConfigProvider) getCachedRow(ctx context.Context, id string) (
	vcdb.VerifierClientConfig, bool) {
	if p.cache == nil {
		return vcdb.VerifierClientConfig{}, false
	}
	data, err := p.cache.Get(ctx, verifierClientConfigCacheNamespace, id)
	if err != nil {
		applog.GetLogger().Warn(ctx, "verifier client config cache get failed",
			applog.String("verifier_id", id), applog.Error(err))
		return vcdb.VerifierClientConfig{}, false
	}
	if data == nil {
		return vcdb.VerifierClientConfig{}, false
	}
	var row vcdb.VerifierClientConfig
	if err := json.Unmarshal(data, &row); err != nil {
		applog.GetLogger().Warn(ctx, "verifier client config cache decode failed",
			applog.String("verifier_id", id), applog.Error(err))
		return vcdb.VerifierClientConfig{}, false
	}
	applog.GetLogger().Debug(ctx, "verifier client config cache hit", applog.String("verifier_id", id))
	return row, true
}

// cacheRow stores row in the cache. Failures are logged, not returned.
func (p *verifierClientConfigProvider) cacheRow(ctx context.Context, id string, row vcdb.VerifierClientConfig) {
	if p.cache == nil {
		return
	}
	data, err := json.Marshal(row)
	if err != nil {
		applog.GetLogger().Warn(ctx, "verifier client config cache encode failed",
			applog.String("verifier_id", id), applog.Error(err))
		return
	}
	if err := p.cache.Put(ctx, verifierClientConfigCacheNamespace, id, data, p.cacheTTLSecs); err != nil {
		applog.GetLogger().Warn(ctx, "verifier client config cache put failed",
			applog.String("verifier_id", id), applog.Error(err))
	}
}
