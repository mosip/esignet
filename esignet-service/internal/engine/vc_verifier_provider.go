package engine

/*
 * This Source Code Form is subject to the terms of the Mozilla Public
 * License, v. 2.0. If a copy of the MPL was not distributed with this
 * file, You can obtain one at https://mozilla.org/MPL/2.0/.
 */

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/mosip/esignet/internal/config"

	"github.com/thunder-id/thunderid/pkg/thunderidengine/providers"
)

// TODO: remove this file (and vc_verifier_provider_test.go) once a real SD-JWT VC verifier is
// available, and register that verifier in NewVCVerifierProviders' place in cmd/esignet/main.go
// (thunderidengine.WithVCVerifierProviders). Everything here is a stand-in for local development.

// FormatSDJWTVC is the credential format identifier for SD-JWT VC.
const FormatSDJWTVC = "dc+sd-jwt"

// NewVCVerifierProviders returns the VC verifier providers keyed by credential format.
func NewVCVerifierProviders(cfg *config.AppConfig) map[string]providers.VCVerifierProvider {
	return map[string]providers.VCVerifierProvider{
		FormatSDJWTVC: newDummySDJWTVCVerifier(cfg),
	}
}

// dummySDJWTVCVerifier is a placeholder SD-JWT VC verifier.
// TODO: it decodes the presentation WITHOUT verifying the issuer signature, issuer trust,
// key binding (nonce/audience) or disclosure digests. Replace with a real implementation
// before use outside local development.
type dummySDJWTVCVerifier struct {
	cfg *config.AppConfig
}

func newDummySDJWTVCVerifier(cfg *config.AppConfig) *dummySDJWTVCVerifier {
	return &dummySDJWTVCVerifier{cfg: cfg}
}

// VPFormatParams returns the signature algorithms advertised for the issuer-signed and key binding JWTs.
func (v *dummySDJWTVCVerifier) VPFormatParams() map[string]interface{} {
	return map[string]interface{}{
		"sd-jwt_alg_values": []string{"ES256", "EdDSA"},
		"kb-jwt_alg_values": []string{"ES256", "EdDSA"},
	}
}

// Verify decodes an SD-JWT VC presentation (<issuer-jwt>~<disclosure>~...~[<kb-jwt>]) and returns
// the issuer-signed claims merged with the named disclosures. No cryptographic checks are done.
func (v *dummySDJWTVCVerifier) Verify(_ context.Context, presentation json.RawMessage,
	params providers.VCVerifierParams) (providers.VerifiedCredential, error) {
	var sdJWT string
	if err := json.Unmarshal(presentation, &sdJWT); err != nil || sdJWT == "" {
		return providers.VerifiedCredential{}, errors.New("sd-jwt presentation must be a non-empty JSON string")
	}

	parts := strings.Split(sdJWT, "~")
	claims, err := decodeJWTPayload(parts[0])
	if err != nil {
		return providers.VerifiedCredential{}, fmt.Errorf("invalid issuer-signed jwt: %w", err)
	}
	// Middle parts are disclosures; the last part is the (possibly empty) key binding JWT.
	for _, d := range parts[1 : len(parts)-1] {
		if d == "" {
			continue
		}
		name, value, ok, err := decodeDisclosure(d)
		if err != nil {
			return providers.VerifiedCredential{}, err
		}
		if ok {
			claims[name] = value
		}
	}
	delete(claims, "_sd")
	delete(claims, "_sd_alg")

	subject, err := resolveSubjectClaim(claims, params.SubjectClaim)
	if err != nil {
		return providers.VerifiedCredential{}, err
	}
	issuer, _ := claims["iss"].(string)
	vct, _ := claims["vct"].(string)

	return providers.VerifiedCredential{
		Format:  FormatSDJWTVC,
		Issuer:  issuer,
		Type:    []string{vct},
		Subject: subject,
		Claims:  claims,
	}, nil
}

func decodeJWTPayload(jwt string) (map[string]interface{}, error) {
	segs := strings.Split(jwt, ".")
	if len(segs) != 3 {
		return nil, errors.New("expected three jwt segments")
	}
	raw, err := base64.RawURLEncoding.DecodeString(segs[1])
	if err != nil {
		return nil, err
	}
	claims := map[string]interface{}{}
	if err := json.Unmarshal(raw, &claims); err != nil {
		return nil, err
	}
	return claims, nil
}

// decodeDisclosure decodes a [salt, name, value] disclosure. Array-element disclosures
// ([salt, value]) are skipped (ok=false).
func decodeDisclosure(d string) (name string, value interface{}, ok bool, err error) {
	raw, err := base64.RawURLEncoding.DecodeString(d)
	if err != nil {
		return "", nil, false, fmt.Errorf("invalid disclosure encoding: %w", err)
	}
	var arr []interface{}
	if err := json.Unmarshal(raw, &arr); err != nil {
		return "", nil, false, fmt.Errorf("invalid disclosure: %w", err)
	}
	if len(arr) != 3 {
		return "", nil, false, nil
	}
	name, isStr := arr[1].(string)
	if !isStr {
		return "", nil, false, errors.New("invalid disclosure: claim name must be a string")
	}
	return name, arr[2], true, nil
}

// resolveSubjectClaim returns the string at the dotted path subjectClaim, or "sub" when unset.
func resolveSubjectClaim(claims map[string]interface{}, subjectClaim string) (string, error) {
	if subjectClaim == "" {
		sub, _ := claims["sub"].(string)
		return sub, nil
	}
	var cur interface{} = claims
	for _, key := range strings.Split(subjectClaim, ".") {
		m, ok := cur.(map[string]interface{})
		if !ok {
			return "", fmt.Errorf("subject claim %q not found", subjectClaim)
		}
		cur = m[key]
	}
	s, ok := cur.(string)
	if !ok || s == "" {
		return "", fmt.Errorf("subject claim %q not found", subjectClaim)
	}
	return s, nil
}
