package engine

/*
 * This Source Code Form is subject to the terms of the Mozilla Public
 * License, v. 2.0. If a copy of the MPL was not distributed with this
 * file, You can obtain one at https://mozilla.org/MPL/2.0/.
 */

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"os"

	"github.com/mosip/esignet/internal/config"
	"github.com/mosip/esignet/internal/engine/shared"
	applog "github.com/mosip/esignet/internal/log"

	"github.com/thunder-id/thunderid/pkg/thunderidengine/common"
	"github.com/thunder-id/thunderid/pkg/thunderidengine/providers"
)

// openID4VPVerifierIDEnv names the env var the flow file (data/flows/flow-esignet.yaml) reads for
// the openid4vp_verify node's presentation_definition_id.
const openID4VPVerifierIDEnv = "MOSIP_ESIGNET_OPENID4VP_VERIFIER_ID"

// setDefaultOpenID4VPVerifierID sets openID4VPVerifierIDEnv to the x509_hash client ID of the
// OpenID4VP signing certificate, unless the env var is already set (an explicit value wins).
// It resolves the certificate exactly as the engine does when it builds x5c (the first key
// GetPublicKeys returns for signingKeyID) and hashes it as the engine does for the x509_hash
// scheme: "x509_hash:" + base64url(SHA-256(DER of the leaf cert)).
func setDefaultOpenID4VPVerifierID(ctx context.Context, cp providers.RuntimeCryptoProvider, signingKeyID string) error {
	if v, ok := os.LookupEnv(openID4VPVerifierIDEnv); ok && v != "" {
		return nil
	}
	keys, err := cp.GetPublicKeys(ctx, providers.PublicKeyFilter{KeyID: signingKeyID})
	if err != nil {
		return fmt.Errorf("load signing key %q: %w", signingKeyID, err)
	}
	if len(keys) == 0 || len(keys[0].CertificateDER) == 0 {
		return fmt.Errorf("no certificate-backed signing key for %q", signingKeyID)
	}
	der := keys[0].CertificateDER
	if len(keys[0].CertificateChainDER) > 0 {
		der = keys[0].CertificateChainDER[0]
	}
	hash := sha256.Sum256(der)
	verifierID := "x509_hash:" + base64.RawURLEncoding.EncodeToString(hash[:])
	if err := os.Setenv(openID4VPVerifierIDEnv, verifierID); err != nil {
		return fmt.Errorf("set %s: %w", openID4VPVerifierIDEnv, err)
	}
	applog.GetLogger().Info(ctx, "derived OpenID4VP verifier ID from signing certificate",
		applog.String("verifierId", verifierID))
	return nil
}

type verifierClientConfigProvider struct {
	cfg *config.AppConfig
}

// NewVerifierClientConfigProvider returns a providers.VCVerifierClientConfigProvider.
//
// It also derives the linked-wallet verifier ID that the flow file reads (see
// setDefaultOpenID4VPVerifierID) from the OpenID4VP signing certificate, so it always matches the
// cert the engine puts in the request's x5c. Call it before the engine reads the flow file (that
// is, as an argument to thunderidengine.New). A failure is logged, not returned: the service still
// starts, but linked-wallet login will fail.
// TODO: it currently returns a hard-coded dummy configuration; back it with real config.
func NewVerifierClientConfigProvider(cfg *config.AppConfig, cp providers.RuntimeCryptoProvider) providers.VCVerifierClientConfigProvider {
	ctx := context.Background()
	signingKeyID := config.GetEngineOpenID4VPConfig(cfg).SigningKeyID
	if err := setDefaultOpenID4VPVerifierID(ctx, cp, signingKeyID); err != nil {
		applog.GetLogger().Warn(ctx, "could not derive OpenID4VP verifier ID; linked-wallet login will fail",
			applog.Error(err))
	}
	return &verifierClientConfigProvider{cfg: cfg}
}

func (p *verifierClientConfigProvider) GetVCVerifierClientConfigByID(_ context.Context, verifierID string) (
	*providers.VCVerifierClientConfig, *common.ServiceError) {
	if verifierID == "" {
		return nil, shared.InvalidRequestError
	}
	return dummyVCVerifierClientConfig(verifierID), nil
}

// dummyVCVerifierClientConfig builds a placeholder verifier config requesting an SD-JWT VC
// with a few identity claims. All values are dummies for local development only.
func dummyVCVerifierClientConfig(verifierID string) *providers.VCVerifierClientConfig {
	enforceTrustedIssuer := false
	enforceKeyBinding := true
	individualIDClaim := "personal_administrative_number"

	return &providers.VCVerifierClientConfig{
		VerifierID: verifierID,
		DCQL: providers.DCQLQuery{
			Credentials: []providers.DCQLCredentialQuery{
				{
					ID:     "dummy_identity_credential",
					Format: "dc+sd-jwt",
					Meta: &providers.DCQLMeta{
						VCTValues: []string{"urn:eudi:pid:1"},
					},
					Claims: []providers.DCQLClaimsQuery{
						{Path: []interface{}{individualIDClaim}},
					},
					RequireCryptographicHolderBinding: true,
				},
			},
		},
		ClaimsOptional:       false,
		TrustedAuthorities:   nil, // empty means any trust anchor is accepted
		EnforceTrustedIssuer: &enforceTrustedIssuer,
		ClientIDScheme:       providers.ClientIDSchemeX509Hash,
		SubjectClaim:         individualIDClaim,
		ClaimMappings:        map[string]string{},
		WalletURI:            "openid4vp://",
		ResponseMode:         providers.ResponseModeDirectPostJWT,
		EnforceKeyBinding:    &enforceKeyBinding,
		VerifierInfo:         nil,
	}
}
