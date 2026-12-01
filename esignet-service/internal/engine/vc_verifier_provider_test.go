/*
 * This Source Code Form is subject to the terms of the Mozilla Public
 * License, v. 2.0. If a copy of the MPL was not distributed with this
 * file, You can obtain one at https://mozilla.org/MPL/2.0/.
 */

package engine

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"

	"github.com/thunder-id/thunderid/pkg/thunderidengine/providers"

	"github.com/mosip/esignet/internal/config"
	"github.com/mosip/esignet/internal/engine/vc/ldp"
)

const (
	testHolderDID = "did:key:z6MkholderTestKey"
	testIssuerDID = "did:key:z6MkissuerTestKey"
)

type stubLDPVerifier struct {
	res                     *ldp.PresentationResult
	err                     error
	gotRaw                  string
	gotChallenge, gotDomain string
}

func (s *stubLDPVerifier) VerifyPresentation(_ context.Context, raw []byte, challenge, domain string) (
	*ldp.PresentationResult, error) {
	s.gotRaw, s.gotChallenge, s.gotDomain = string(raw), challenge, domain
	return s.res, s.err
}

func newStubLDPResult() *ldp.PresentationResult {
	return &ldp.PresentationResult{
		Format: ldp.FormatLDPVC,
		Holder: testHolderDID,
		Claims: map[string]any{"id": testHolderDID, "uin": "8267411571", "address": map[string]any{"city": "Pune"}},
	}
}

func (ts *VCVerifierProviderTestSuite) TestNewVCVerifierProviders_RegistersLDPVC() {
	for _, issuers := range [][]string{nil, {testIssuerDID}} {
		cfg := &config.AppConfig{VPConfig: config.VerifiedPresentationConfig{
			LDPVC: config.LDPVCConfig{TrustedIssuers: issuers},
		}}
		verifiers, err := NewVCVerifierProviders(cfg)
		require.NoError(ts.T(), err)
		require.Contains(ts.T(), verifiers, ldp.FormatLDPVC)
		require.Len(ts.T(), verifiers, 1)
	}
}

func (ts *VCVerifierProviderTestSuite) TestNewVCVerifierProviders_BadContextsDir() {
	cfg := &config.AppConfig{VPConfig: config.VerifiedPresentationConfig{
		LDPVC: config.LDPVCConfig{ContextsDir: ts.T().TempDir()},
	}}
	_, err := NewVCVerifierProviders(cfg)
	require.Error(ts.T(), err)
}

func (ts *VCVerifierProviderTestSuite) TestVerify_PassesBindingAndMapsResult() {
	stub := &stubLDPVerifier{res: newStubLDPResult()}
	p := &ldpVCVerifierProvider{verifier: stub}

	cred, err := p.Verify(context.Background(), json.RawMessage(`{"vp":1}`), providers.VCVerifierParams{
		Nonce: "nonce-1", Audience: "client-1",
	})
	require.NoError(ts.T(), err)
	require.Equal(ts.T(), `{"vp":1}`, stub.gotRaw)
	require.Equal(ts.T(), "nonce-1", stub.gotChallenge)
	require.Equal(ts.T(), "client-1", stub.gotDomain)
	require.Equal(ts.T(), ldp.FormatLDPVC, cred.Format)
	require.Equal(ts.T(), testHolderDID, cred.Subject)
	require.Equal(ts.T(), newStubLDPResult().Claims, cred.Claims[ldpCredentialSubjectClaim])
}

func (ts *VCVerifierProviderTestSuite) TestVerify_SubjectClaim() {
	p := &ldpVCVerifierProvider{verifier: &stubLDPVerifier{res: newStubLDPResult()}}

	cred, err := p.Verify(context.Background(), json.RawMessage("{}"), providers.VCVerifierParams{SubjectClaim: "credentialSubject.uin"})
	require.NoError(ts.T(), err)
	require.Equal(ts.T(), "8267411571", cred.Subject)

	for _, path := range []string{"credentialSubject.missing", "credentialSubject.address", "credentialSubject.uin.x"} {
		_, err = p.Verify(context.Background(), json.RawMessage("{}"), providers.VCVerifierParams{SubjectClaim: path})
		require.Error(ts.T(), err, path)
	}
}

func (ts *VCVerifierProviderTestSuite) TestVPFormatParams() {
	params := (&ldpVCVerifierProvider{}).VPFormatParams()
	require.Equal(ts.T(), ldpProofTypes, params["proof_type_values"])
	require.Equal(ts.T(), ldpCryptosuites, params["cryptosuite_values"])
}

func (ts *VCVerifierProviderTestSuite) TestVerify_VerifierErrorReturned() {
	p := &ldpVCVerifierProvider{verifier: &stubLDPVerifier{err: ldp.ErrHolderBinding}}

	_, err := p.Verify(context.Background(), json.RawMessage("{}"), providers.VCVerifierParams{})
	require.True(ts.T(), errors.Is(err, ldp.ErrHolderBinding))
}

type VCVerifierProviderTestSuite struct {
	suite.Suite
}

func TestVCVerifierProviderTestSuite(t *testing.T) {
	suite.Run(t, new(VCVerifierProviderTestSuite))
}
