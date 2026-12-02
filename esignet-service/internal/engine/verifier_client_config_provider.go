package engine

/*
 * This Source Code Form is subject to the terms of the Mozilla Public
 * License, v. 2.0. If a copy of the MPL was not distributed with this
 * file, You can obtain one at https://mozilla.org/MPL/2.0/.
 */

import (
	"context"

	"github.com/mosip/esignet/internal/config"
	"github.com/mosip/esignet/internal/engine/shared"

	"github.com/thunder-id/thunderid/pkg/thunderidengine/common"
	"github.com/thunder-id/thunderid/pkg/thunderidengine/providers"
)

type verifierClientConfigProvider struct {
	cfg *config.AppConfig
}

// NewVerifierClientConfigProvider returns a providers.VCVerifierClientConfigProvider.
// TODO: it currently returns a hard-coded dummy configuration; back it with real config.
func NewVerifierClientConfigProvider(cfg *config.AppConfig) providers.VCVerifierClientConfigProvider {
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
	individualIDClaim := "uin"
	credentialType := "https://example.com/credentials/DummyIdentityCredential"

	return &providers.VCVerifierClientConfig{
		VerifierID: verifierID,
		DCQL: providers.DCQLQuery{
			Credentials: []providers.DCQLCredentialQuery{
				{
					ID:     "dummy_identity_credential",
					Format: "dc+sd-jwt",
					Meta: &providers.DCQLMeta{
						VCTValues: []string{credentialType},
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
		ClientIDScheme:       providers.ClientIDSchemePreRegistered,
		ClientID:             "dummy-verifier-client",
		SubjectClaim:         individualIDClaim,
		ClaimMappings:        map[string]string{},
		WalletURI:            "openid4vp://",
		ResponseMode:         providers.ResponseModeDirectPostJWT,
		EnforceKeyBinding:    &enforceKeyBinding,
		VerifierInfo:         nil,
	}
}
