package engine

/*
 * This Source Code Form is subject to the terms of the Mozilla Public
 * License, v. 2.0. If a copy of the MPL was not distributed with this
 * file, You can obtain one at https://mozilla.org/MPL/2.0/.
 */

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/mosip/esignet/internal/config"
	"github.com/mosip/esignet/internal/engine/vc/ldp"

	"github.com/thunder-id/thunderid/pkg/thunderidengine/providers"
)

// ldpCredentialSubjectClaim is the credential member the verified ldp_vc claims are returned under,
// so DCQL claim paths address them from the credential root (e.g. ["credentialSubject", "uin"]).
const ldpCredentialSubjectClaim = "credentialSubject"

// ldpPresentationVerifier is the part of *ldp.Verifier the provider uses.
type ldpPresentationVerifier interface {
	VerifyPresentation(ctx context.Context, raw []byte, challenge, domain string) (*ldp.PresentationResult, error)
}

type ldpVCVerifierProvider struct {
	verifier ldpPresentationVerifier
}

var _ providers.VCVerifierProvider = (*ldpVCVerifierProvider)(nil)

// NewVCVerifierProviders returns the VC verifier providers to register with the engine, keyed by
// OpenID4VP credential format. They add to, or replace, the engine's built-in verifiers.
func NewVCVerifierProviders(cfg *config.AppConfig) (map[string]providers.VCVerifierProvider, error) {
	ldpVerifier, err := newLDPVCVerifierProvider(cfg.VPConfig.LDPVC)
	if err != nil {
		return nil, err
	}
	return map[string]providers.VCVerifierProvider{ldp.FormatLDPVC: ldpVerifier}, nil
}

// newLDPVCVerifierProvider builds the ldp_vc verifier. It accepts credentials of the configured
// trusted issuers only, so with none configured it rejects every credential.
func newLDPVCVerifierProvider(cfg config.LDPVCConfig) (*ldpVCVerifierProvider, error) {
	v, err := ldp.New(ldp.Config{
		ContextsDir:    cfg.ContextsDir,
		TrustedIssuers: cfg.TrustedIssuers,
	})
	if err != nil {
		return nil, fmt.Errorf("build ldp_vc verifier: %w", err)
	}
	return &ldpVCVerifierProvider{verifier: v}, nil
}

// ldpProofTypes and ldpCryptosuites are the proof types and Data Integrity cryptosuites the ldp_vc
// verifier checks, advertised to wallets in vp_formats_supported.
var (
	ldpProofTypes = []string{
		"DataIntegrityProof", "Ed25519Signature2018", "Ed25519Signature2020",
		"EcdsaSecp256k1Signature2019", "JsonWebSignature2020",
	}
	ldpCryptosuites = []string{"eddsa-rdfc-2022", "ecdsa-rdfc-2019"}
)

// VPFormatParams returns the ldp_vc vp_formats_supported parameters (OpenID4VP Appendix B.1.3).
func (p *ldpVCVerifierProvider) VPFormatParams() map[string]interface{} {
	return map[string]interface{}{
		"proof_type_values":  ldpProofTypes,
		"cryptosuite_values": ldpCryptosuites,
	}
}

// Verify verifies an ldp_vc presentation bound to params.Nonce (proof challenge) and
// params.Audience (proof domain). The holder binding and issuer trust are always enforced, so
// params.EnforceTrustedIssuer changes nothing. The subject is the claim at params.SubjectClaim when
// set, else the holder DID.
func (p *ldpVCVerifierProvider) Verify(ctx context.Context, presentation json.RawMessage,
	params providers.VCVerifierParams) (providers.VerifiedCredential, error) {
	res, err := p.verifier.VerifyPresentation(ctx, presentation, params.Nonce, params.Audience)
	if err != nil {
		return providers.VerifiedCredential{}, err
	}

	claims := map[string]any{ldpCredentialSubjectClaim: res.Claims}
	subject := res.Holder
	if params.SubjectClaim != "" {
		if subject, err = stringClaimAt(claims, params.SubjectClaim); err != nil {
			return providers.VerifiedCredential{}, err
		}
	}
	return providers.VerifiedCredential{
		Format:  res.Format,
		Subject: subject,
		Claims:  claims,
	}, nil
}

// stringClaimAt returns the non-empty string at the dotted claim path in claims.
func stringClaimAt(claims map[string]any, path string) (string, error) {
	var value any = claims
	for segment := range strings.SplitSeq(path, ".") {
		obj, ok := value.(map[string]any)
		if !ok {
			return "", fmt.Errorf("ldp_vc: credential missing subject claim %s", path)
		}
		value = obj[segment]
	}
	s, ok := value.(string)
	if !ok || s == "" {
		return "", fmt.Errorf("ldp_vc: credential missing subject claim %s", path)
	}
	return s, nil
}
