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
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/suite"
	"github.com/thunder-id/thunderid/pkg/thunderidengine/common"
	"github.com/thunder-id/thunderid/pkg/thunderidengine/providers"

	"github.com/mosip/esignet/internal/config"
	"github.com/mosip/esignet/internal/engine/runtimestores/inmemory"
	"github.com/mosip/esignet/internal/engine/shared"
	vcdb "github.com/mosip/esignet/internal/verifierclientconfig/db"
)

// fakeVerifierClientConfigQuerier returns a fixed row/error and counts calls.
type fakeVerifierClientConfigQuerier struct {
	row   vcdb.VerifierClientConfig
	err   error
	calls int
}

func (f *fakeVerifierClientConfigQuerier) GetActiveVerifierClientConfig(_ context.Context, id string) (
	vcdb.VerifierClientConfig, error) {
	f.calls++
	if f.err != nil {
		return vcdb.VerifierClientConfig{}, f.err
	}
	if id != f.row.ID {
		return vcdb.VerifierClientConfig{}, sql.ErrNoRows
	}
	return f.row, nil
}

// fakeTrustedIssuerResolver resolves known thumbprints to certificates keyed by a fixed SKI.
type fakeTrustedIssuerResolver struct {
	byThumbprint map[string]string // thumbprint -> SKI
	calls        int
}

type errorRuntimeStore struct {
	providers.RuntimeStoreProvider
	getErr error
	putErr error
}

func (s *errorRuntimeStore) Get(
	_ context.Context, _ providers.RuntimeStoreNamespace, _ string,
) ([]byte, error) {
	return nil, s.getErr
}

func (s *errorRuntimeStore) Put(
	_ context.Context, _ providers.RuntimeStoreNamespace, _ string, _ []byte, _ int64,
) error {
	return s.putErr
}

func (f *fakeTrustedIssuerResolver) Resolve(_ context.Context, thumbprints []string) (
	map[string]*x509.Certificate, error) {
	f.calls++
	out := map[string]*x509.Certificate{}
	for _, tp := range thumbprints {
		ski, ok := f.byThumbprint[tp]
		if !ok {
			return nil, fmt.Errorf("read trusted issuer CA %s: file does not exist", tp)
		}
		out[ski] = &x509.Certificate{Raw: []byte(ski)}
	}
	return out, nil
}

const (
	testCATP1  = "1111111111111111111111111111111111111111111111111111111111111111"
	testCATP2  = "2222222222222222222222222222222222222222222222222222222222222222"
	testCASKI1 = "TXuS-3aRebw1j25Pkfxj1jw6cjQ"
	testCASKI2 = "AQID"
)

func vcNullStr(s string) sql.NullString { return sql.NullString{String: s, Valid: true} }

type VerifierClientConfigProviderTestSuite struct {
	suite.Suite
	ctx     context.Context
	cfg     *config.AppConfig
	q       *fakeVerifierClientConfigQuerier
	issuers *fakeTrustedIssuerResolver
	p       providers.VCVerifierClientConfigProvider
}

func TestVerifierClientConfigProviderTestSuite(t *testing.T) {
	suite.Run(t, new(VerifierClientConfigProviderTestSuite))
}

func (ts *VerifierClientConfigProviderTestSuite) SetupTest() {
	ts.ctx = context.Background()
	ts.cfg = &config.AppConfig{VPConfig: config.VerifiedPresentationConfig{VerifierClientConfigCacheTTLSecs: 3600}}
	ts.q = &fakeVerifierClientConfigQuerier{row: vcdb.VerifierClientConfig{
		ID:                "esignet-linked-wallet",
		WalletURI:         vcNullStr("openid4vp://authorize"),
		ClientIDScheme:    "x509_san_dns",
		ResponseMode:      "direct_post.jwt",
		CredentialFormat:  "dc+sd-jwt",
		CredentialType:    "https://mosip.io/vct/NationalIDCredential",
		IndividualIDClaim: "uin",
		TrustedIssuers:    `["` + testCATP1 + `"]`,
		ClaimMappings:     vcNullStr(`{"uin":"individual_id"}`),
		IsActive:          true,
		CrDtimes:          time.Now(),
	}}
	ts.issuers = &fakeTrustedIssuerResolver{
		byThumbprint: map[string]string{testCATP1: testCASKI1, testCATP2: testCASKI2},
	}
	ts.p = NewVerifierClientConfigProviderWithQuerier(ts.q, ts.issuers, inmemory.Initialize("test"), ts.cfg)
}

func (ts *VerifierClientConfigProviderTestSuite) get() *providers.VCVerifierClientConfig {
	cfg, svcErr := ts.p.GetVCVerifierClientConfigByID(ts.ctx, "esignet-linked-wallet")
	ts.Require().Nil(svcErr)
	return cfg
}

func (ts *VerifierClientConfigProviderTestSuite) TestReturnsFullConfig() {
	cfg := ts.get()

	ts.Assert().Equal("esignet-linked-wallet", cfg.VerifierID)
	ts.Assert().False(cfg.ClaimsOptional)
	ts.Assert().Equal(providers.ClientIDSchemeX509SanDNS, cfg.ClientIDScheme)
	ts.Assert().Empty(cfg.ClientID)
	ts.Assert().Equal("uin", cfg.SubjectClaim)
	ts.Assert().Equal(map[string]string{"uin": "individual_id"}, cfg.ClaimMappings)
	ts.Assert().Equal("openid4vp://authorize", cfg.WalletURI)
	ts.Assert().Equal(providers.ResponseModeDirectPostJWT, cfg.ResponseMode)
	ts.Require().NotNil(cfg.EnforceTrustedIssuer)
	ts.Assert().True(*cfg.EnforceTrustedIssuer, "trusted issuer enforcement defaults to on")
	ts.Assert().Nil(cfg.EnforceKeyBinding, "no row override keeps the engine default")
	ts.Require().Len(cfg.TrustedAuthorities, 1)
	ts.Assert().Contains(cfg.TrustedAuthorities, testCASKI1)
}

// TestDCQLMatchesTemplate pins the exact DCQL JSON sent to the wallet.
func (ts *VerifierClientConfigProviderTestSuite) TestDCQLMatchesTemplate() {
	got, err := json.Marshal(ts.get().DCQL)
	ts.Require().NoError(err)
	ts.Assert().JSONEq(`{"credentials":[{
		"id":"esignet-linked-wallet",
		"format":"dc+sd-jwt",
		"meta":{"vct_values":["https://mosip.io/vct/NationalIDCredential"]},
		"claims":[{"path":["uin"]}],
		"trusted_authorities":[{"type":"aki","values":["`+testCASKI1+`"]}],
		"require_cryptographic_holder_binding":true
	}]}`, string(got))
}

func (ts *VerifierClientConfigProviderTestSuite) TestDCQLNestedClaimPathAndSortedAKIs() {
	ts.q.row.IndividualIDClaim = "credentialSubject.UIN"
	ts.q.row.TrustedIssuers = `["` + testCATP1 + `","` + testCATP2 + `"]`

	cfg := ts.get()
	cq := cfg.DCQL.Credentials[0]
	ts.Assert().Equal([]interface{}{"credentialSubject", "UIN"}, cq.Claims[0].Path)
	ts.Assert().Equal([]string{testCASKI2, testCASKI1}, cq.TrustedAuthorities[0].Values,
		"aki values are sorted for a deterministic request object")
	ts.Assert().Equal("credentialSubject.UIN", cfg.SubjectClaim)
}

func (ts *VerifierClientConfigProviderTestSuite) TestNullableColumnsUseEngineDefaults() {
	ts.q.row.WalletURI = sql.NullString{}
	ts.q.row.ClaimMappings = sql.NullString{}
	ts.q.row.AdditionalConfig = sql.NullString{}

	cfg := ts.get()
	ts.Assert().Empty(cfg.WalletURI)
	ts.Assert().Equal(providers.ClientIDSchemeX509SanDNS, cfg.ClientIDScheme)
	ts.Assert().Equal(providers.ResponseModeDirectPostJWT, cfg.ResponseMode)
	ts.Assert().Nil(cfg.ClaimMappings)
	ts.Assert().True(*cfg.EnforceTrustedIssuer)
	ts.Require().NotNil(cfg.DCQL.Credentials[0].RequireCryptographicHolderBinding)
	ts.Assert().True(*cfg.DCQL.Credentials[0].RequireCryptographicHolderBinding)
}

func (ts *VerifierClientConfigProviderTestSuite) TestAdditionalConfigOverrides() {
	ts.q.row.AdditionalConfig = vcNullStr(`{"enforce_trusted_issuer":false,"enforce_key_binding":false,"future_key":1}`)

	cfg := ts.get()
	ts.Assert().False(*cfg.EnforceTrustedIssuer)
	ts.Require().NotNil(cfg.EnforceKeyBinding)
	ts.Assert().False(*cfg.EnforceKeyBinding)
	ts.Require().NotNil(cfg.DCQL.Credentials[0].RequireCryptographicHolderBinding)
	ts.Assert().False(*cfg.DCQL.Credentials[0].RequireCryptographicHolderBinding)
	ts.Assert().Len(cfg.TrustedAuthorities, 1, "listed CAs are still resolved and sent as a hint")
}

// TestEnforcementOffWithoutCAs mirrors the dev/CI seed row: any issuer is accepted and the DCQL
// carries no trusted_authorities; the trusted issuer CA files are never read.
func (ts *VerifierClientConfigProviderTestSuite) TestEnforcementOffWithoutCAs() {
	ts.q.row.TrustedIssuers = `[]`
	ts.q.row.AdditionalConfig = vcNullStr(`{"enforce_trusted_issuer":false}`)

	cfg := ts.get()
	ts.Assert().False(*cfg.EnforceTrustedIssuer)
	ts.Assert().Empty(cfg.TrustedAuthorities)
	ts.Assert().Empty(cfg.DCQL.Credentials[0].TrustedAuthorities)
	ts.Assert().Equal(0, ts.issuers.calls)
}

func (ts *VerifierClientConfigProviderTestSuite) TestPreRegisteredScheme() {
	ts.q.row.ClientIDScheme = "pre-registered"
	ts.q.row.ClientID = vcNullStr("esignet-verifier")

	cfg := ts.get()
	ts.Assert().Equal(providers.ClientIDSchemePreRegistered, cfg.ClientIDScheme)
	ts.Assert().Equal("esignet-verifier", cfg.ClientID)
}

func (ts *VerifierClientConfigProviderTestSuite) TestX509HashDoesNotRequireConfiguredClientID() {
	ts.q.row.ClientIDScheme = "x509_hash"
	ts.q.row.ClientID = sql.NullString{}

	cfg := ts.get()
	ts.Assert().Equal(providers.ClientIDSchemeX509Hash, cfg.ClientIDScheme)
	ts.Assert().Empty(cfg.ClientID)
}

func (ts *VerifierClientConfigProviderTestSuite) TestUnknownOrBlankIDIsClientError() {
	for _, id := range []string{"no-such-wallet", "", "   "} {
		_, svcErr := ts.p.GetVCVerifierClientConfigByID(ts.ctx, id)
		ts.Require().NotNil(svcErr, "id %q", id)
		ts.Assert().Equal(common.ClientErrorType, svcErr.Type)
		ts.Assert().Equal(shared.VerifierClientConfigNotFoundError.Code, svcErr.Code)
	}
}

func (ts *VerifierClientConfigProviderTestSuite) TestDatabaseFailureIsServerError() {
	ts.q.err = errors.New("connection refused")
	_, svcErr := ts.p.GetVCVerifierClientConfigByID(ts.ctx, "esignet-linked-wallet")
	ts.Require().NotNil(svcErr)
	ts.Assert().Equal(common.ServerErrorType, svcErr.Type)
}

func (ts *VerifierClientConfigProviderTestSuite) TestMisconfiguredRowsAreServerErrors() {
	cases := map[string]func(r *vcdb.VerifierClientConfig){
		"unsupported format":          func(r *vcdb.VerifierClientConfig) { r.CredentialFormat = "ldp_vc" },
		"empty credential type":       func(r *vcdb.VerifierClientConfig) { r.CredentialType = " " },
		"empty individual id claim":   func(r *vcdb.VerifierClientConfig) { r.IndividualIDClaim = "" },
		"malformed claim path":        func(r *vcdb.VerifierClientConfig) { r.IndividualIDClaim = "a..b" },
		"blank client_id_scheme":      func(r *vcdb.VerifierClientConfig) { r.ClientIDScheme = " " },
		"unknown client_id_scheme":    func(r *vcdb.VerifierClientConfig) { r.ClientIDScheme = "did" },
		"pre-registered no client_id": func(r *vcdb.VerifierClientConfig) { r.ClientIDScheme = "pre-registered" },
		"blank response_mode":         func(r *vcdb.VerifierClientConfig) { r.ResponseMode = " " },
		"unknown response_mode":       func(r *vcdb.VerifierClientConfig) { r.ResponseMode = "fragment" },
		"trusted_issuers not json":    func(r *vcdb.VerifierClientConfig) { r.TrustedIssuers = "abc" },
		"no CA while enforcing":       func(r *vcdb.VerifierClientConfig) { r.TrustedIssuers = "[]" },
		"trusted issuer file missing": func(r *vcdb.VerifierClientConfig) {
			r.TrustedIssuers = `["` + strings.Repeat("3", 64) + `"]`
		},
		"claim_mappings not object":  func(r *vcdb.VerifierClientConfig) { r.ClaimMappings = vcNullStr(`["x"]`) },
		"additional_config not json": func(r *vcdb.VerifierClientConfig) { r.AdditionalConfig = vcNullStr(`{`) },
	}
	for name, mutate := range cases {
		ts.Run(name, func() {
			ts.SetupTest()
			mutate(&ts.q.row)
			_, svcErr := ts.p.GetVCVerifierClientConfigByID(ts.ctx, "esignet-linked-wallet")
			ts.Require().NotNil(svcErr)
			ts.Assert().Equal(common.ServerErrorType, svcErr.Type)
			ts.Assert().Equal(shared.VerifierClientConfigInvalidError.Code, svcErr.Code)
		})
	}
}

// TestRowIsCachedAcrossCalls mirrors Thunder calling the provider three times per login: only the
// first call reaches the database.
func (ts *VerifierClientConfigProviderTestSuite) TestRowIsCachedAcrossCalls() {
	for range 3 {
		ts.get()
	}
	ts.Assert().Equal(1, ts.q.calls)
}

func (ts *VerifierClientConfigProviderTestSuite) TestNotFoundIsNotCached() {
	for range 2 {
		_, _ = ts.p.GetVCVerifierClientConfigByID(ts.ctx, "no-such-wallet")
	}
	ts.Assert().Equal(2, ts.q.calls)
}

func (ts *VerifierClientConfigProviderTestSuite) TestWorksWithoutCache() {
	p := NewVerifierClientConfigProviderWithQuerier(ts.q, ts.issuers, nil, ts.cfg)
	for range 2 {
		_, svcErr := p.GetVCVerifierClientConfigByID(ts.ctx, "esignet-linked-wallet")
		ts.Require().Nil(svcErr)
	}
	ts.Assert().Equal(2, ts.q.calls)
}

func (ts *VerifierClientConfigProviderTestSuite) TestCacheErrorsDoNotFailConfigLookup() {
	cacheErr := errors.New("cache unavailable")
	p := NewVerifierClientConfigProviderWithQuerier(ts.q, ts.issuers,
		&errorRuntimeStore{getErr: cacheErr, putErr: cacheErr}, ts.cfg)

	config, svcErr := p.GetVCVerifierClientConfigByID(ts.ctx, "esignet-linked-wallet")
	ts.Require().Nil(svcErr)
	ts.Require().NotNil(config)
	ts.Assert().Equal(1, ts.q.calls)
}

func (ts *VerifierClientConfigProviderTestSuite) TestProviderStartsWhenTrustedIssuerDirectoryIsMissing() {
	conn, _, err := sqlmock.New()
	ts.Require().NoError(err)
	ts.T().Cleanup(func() { _ = conn.Close() })
	db := sqlx.NewDb(conn, "postgres")
	cfg := &config.AppConfig{VPConfig: config.VerifiedPresentationConfig{
		TrustedIssuers: config.TrustedIssuersConfig{
			Dir:          filepath.Join(ts.T().TempDir(), "missing"),
			CacheTTLSecs: 60,
		},
	}}

	provider, anchors, err := NewVerifierClientConfigProvider(db, nil, cfg)
	ts.Require().NoError(err)
	ts.Assert().NotNil(provider)
	ts.Assert().Empty(anchors)
}

func (ts *VerifierClientConfigProviderTestSuite) TestProviderRejectsInvalidTrustedIssuerFile() {
	conn, _, err := sqlmock.New()
	ts.Require().NoError(err)
	ts.T().Cleanup(func() { _ = conn.Close() })
	db := sqlx.NewDb(conn, "postgres")
	dir := ts.T().TempDir()
	ts.Require().NoError(os.WriteFile(filepath.Join(dir, "invalid.pem"), []byte("not a certificate"), 0o600))
	cfg := &config.AppConfig{VPConfig: config.VerifiedPresentationConfig{
		TrustedIssuers: config.TrustedIssuersConfig{Dir: dir, CacheTTLSecs: 60},
	}}

	provider, anchors, err := NewVerifierClientConfigProvider(db, nil, cfg)
	ts.Assert().Error(err)
	ts.Assert().Nil(provider)
	ts.Assert().Nil(anchors)
}
