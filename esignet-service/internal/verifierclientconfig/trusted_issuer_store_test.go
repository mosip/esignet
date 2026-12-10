/*
 * This Source Code Form is subject to the terms of the Mozilla Public
 * License, v. 2.0. If a copy of the MPL was not distributed with this
 * file, You can obtain one at https://mozilla.org/MPL/2.0/.
 */

package verifierclientconfig

import (
	"context"
	"crypto/ecdsa"
	"crypto/sha1" //nolint:gosec // RFC 5280 key identifier method, not a security hash.
	"crypto/x509"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/suite"
)

type TrustedIssuerStoreTestSuite struct {
	suite.Suite
	dir   string
	store *trustedIssuerStore
	now   time.Time
	ctx   context.Context
}

func TestTrustedIssuerStoreTestSuite(t *testing.T) {
	suite.Run(t, new(TrustedIssuerStoreTestSuite))
}

func (ts *TrustedIssuerStoreTestSuite) SetupTest() {
	ts.dir = ts.T().TempDir()
	ts.now = time.Now()
	ts.store = newTrustedIssuerStore(ts.dir, 24*time.Hour)
	ts.store.now = func() time.Time { return ts.now }
	ts.ctx = context.Background()
}

func (ts *TrustedIssuerStoreTestSuite) TestResolveReturnsCertsKeyedBySKI() {
	a := newTestCert(ts.T(), certOpts{isCA: true})
	b := newTestCert(ts.T(), certOpts{isCA: true})
	writeTrustedIssuerCA(ts.T(), ts.dir, a)
	writeTrustedIssuerCA(ts.T(), ts.dir, b)

	got, err := ts.store.Resolve(ts.ctx, []string{a.thumbprint, b.thumbprint})
	ts.Require().NoError(err)
	ts.Require().Len(got, 2)
	ts.Assert().Equal(a.der, got[a.aki].Raw)
	ts.Assert().Equal(b.der, got[b.aki].Raw)
}

func (ts *TrustedIssuerStoreTestSuite) TestResolveUsesSubjectKeyIdExtension() {
	c := newTestCert(ts.T(), certOpts{isCA: true, ski: []byte{1, 2, 3}})
	writeTrustedIssuerCA(ts.T(), ts.dir, c)
	got, err := ts.store.Resolve(ts.ctx, []string{c.thumbprint})
	ts.Require().NoError(err)
	ts.Assert().Contains(got, "AQID") // base64url of 01 02 03
}

func (ts *TrustedIssuerStoreTestSuite) TestSubjectKeyIDFallsBackToKeyHash() {
	c := newTestCert(ts.T(), certOpts{isCA: true})
	cert, err := x509.ParseCertificate(c.der)
	ts.Require().NoError(err)
	cert.SubjectKeyId = nil // as if the extension were absent

	got, err := subjectKeyID(cert)
	ts.Require().NoError(err)
	// RFC 5280 method 1: SHA-1 of the subjectPublicKey bits (for EC, the uncompressed
	// point) — the same fallback Thunder's trust store uses.
	ecdhKey, err := cert.PublicKey.(*ecdsa.PublicKey).ECDH()
	ts.Require().NoError(err)
	sum := sha1.Sum(ecdhKey.Bytes()) //nolint:gosec // RFC 5280 key identifier method.
	ts.Assert().Equal(base64.RawURLEncoding.EncodeToString(sum[:]), got)
}

func (ts *TrustedIssuerStoreTestSuite) TestResolveRejectsEmptyList() {
	_, err := ts.store.Resolve(ts.ctx, nil)
	ts.Assert().Error(err)
}

func (ts *TrustedIssuerStoreTestSuite) TestResolveRejectsMalformedThumbprints() {
	for _, tp := range []string{
		"../../etc/passwd",
		"ABCDEF" + strings.Repeat("0", 58), // uppercase hex
		strings.Repeat("a", 63),
		strings.Repeat("g", 64),
		"",
	} {
		_, err := ts.store.Resolve(ts.ctx, []string{tp})
		ts.Assert().ErrorIs(err, errInvalidThumbprint, "thumbprint %q", tp)
	}
}

func (ts *TrustedIssuerStoreTestSuite) TestResolveFailsWhenFileMissing() {
	c := newTestCert(ts.T(), certOpts{isCA: true})
	_, err := ts.store.Resolve(ts.ctx, []string{c.thumbprint})
	ts.Assert().ErrorIs(err, os.ErrNotExist)
}

func (ts *TrustedIssuerStoreTestSuite) TestResolveFailsWhenContentDoesNotMatchName() {
	a := newTestCert(ts.T(), certOpts{isCA: true})
	b := newTestCert(ts.T(), certOpts{isCA: true})
	writeFile(ts.T(), ts.dir, a.thumbprint+".pem", b.pem()) // swapped content

	_, err := ts.store.Resolve(ts.ctx, []string{a.thumbprint})
	ts.Assert().ErrorContains(err, "does not match")
}

func (ts *TrustedIssuerStoreTestSuite) TestResolveFailsForNonPEM() {
	c := newTestCert(ts.T(), certOpts{isCA: true})
	writeFile(ts.T(), ts.dir, c.thumbprint+".pem", []byte("not a pem"))

	_, err := ts.store.Resolve(ts.ctx, []string{c.thumbprint})
	ts.Assert().ErrorContains(err, "not a PEM CERTIFICATE")
}

func (ts *TrustedIssuerStoreTestSuite) TestResolveRejectsMultipleCertificatesInOneFile() {
	a := newTestCert(ts.T(), certOpts{isCA: true})
	b := newTestCert(ts.T(), certOpts{isCA: true})
	data := append(append([]byte{}, a.pem()...), b.pem()...)
	writeFile(ts.T(), ts.dir, a.thumbprint+".pem", data)

	_, err := ts.store.Resolve(ts.ctx, []string{a.thumbprint})
	ts.Assert().ErrorContains(err, "exactly one PEM CERTIFICATE")
}

func (ts *TrustedIssuerStoreTestSuite) TestResolveRejectsTrailingContent() {
	c := newTestCert(ts.T(), certOpts{isCA: true})
	data := append(append([]byte{}, c.pem()...), []byte("unexpected")...)
	writeFile(ts.T(), ts.dir, c.thumbprint+".pem", data)

	_, err := ts.store.Resolve(ts.ctx, []string{c.thumbprint})
	ts.Assert().ErrorContains(err, "exactly one PEM CERTIFICATE")
}

func (ts *TrustedIssuerStoreTestSuite) TestResolveAllowsTrailingWhitespace() {
	c := newTestCert(ts.T(), certOpts{isCA: true})
	data := append(append([]byte{}, c.pem()...), []byte("\n\t ")...)
	writeFile(ts.T(), ts.dir, c.thumbprint+".pem", data)

	got, err := ts.store.Resolve(ts.ctx, []string{c.thumbprint})
	ts.Require().NoError(err)
	ts.Assert().Contains(got, c.aki)
}

func (ts *TrustedIssuerStoreTestSuite) TestResolveFailsForNonCA() {
	c := newTestCert(ts.T(), certOpts{isCA: false})
	writeTrustedIssuerCA(ts.T(), ts.dir, c)

	_, err := ts.store.Resolve(ts.ctx, []string{c.thumbprint})
	ts.Assert().ErrorContains(err, "not a CA")
}

func (ts *TrustedIssuerStoreTestSuite) TestResolveSkipsExpiredAnchorDuringRotation() {
	expired := newTestCert(ts.T(), certOpts{isCA: true,
		notBefore: ts.now.Add(-48 * time.Hour), notAfter: ts.now.Add(-time.Hour)})
	current := newTestCert(ts.T(), certOpts{isCA: true})
	writeTrustedIssuerCA(ts.T(), ts.dir, expired)
	writeTrustedIssuerCA(ts.T(), ts.dir, current)

	got, err := ts.store.Resolve(ts.ctx, []string{expired.thumbprint, current.thumbprint})
	ts.Require().NoError(err)
	ts.Assert().Len(got, 1)
	ts.Assert().Contains(got, current.aki)
}

func (ts *TrustedIssuerStoreTestSuite) TestResolveFailsWhenAllAnchorsExpired() {
	expired := newTestCert(ts.T(), certOpts{isCA: true,
		notBefore: ts.now.Add(-48 * time.Hour), notAfter: ts.now.Add(-time.Hour)})
	writeTrustedIssuerCA(ts.T(), ts.dir, expired)

	_, err := ts.store.Resolve(ts.ctx, []string{expired.thumbprint})
	ts.Assert().ErrorIs(err, errNoUsableTrustedIssuer)
}

func (ts *TrustedIssuerStoreTestSuite) TestResolveRejectsDuplicateSKI() {
	a := newTestCert(ts.T(), certOpts{isCA: true, ski: []byte{9, 9, 9}})
	b := newTestCert(ts.T(), certOpts{isCA: true, ski: []byte{9, 9, 9}})
	writeTrustedIssuerCA(ts.T(), ts.dir, a)
	writeTrustedIssuerCA(ts.T(), ts.dir, b)

	_, err := ts.store.Resolve(ts.ctx, []string{a.thumbprint, b.thumbprint})
	ts.Assert().ErrorContains(err, "same subject key identifier")
}

func (ts *TrustedIssuerStoreTestSuite) TestResolveServesFromCacheUntilTTL() {
	c := newTestCert(ts.T(), certOpts{isCA: true})
	writeTrustedIssuerCA(ts.T(), ts.dir, c)
	_, err := ts.store.Resolve(ts.ctx, []string{c.thumbprint})
	ts.Require().NoError(err)

	// Removing the file is not noticed while the cached copy is fresh.
	ts.Require().NoError(os.Remove(filepath.Join(ts.dir, c.thumbprint+".pem")))
	ts.now = ts.now.Add(23 * time.Hour)
	_, err = ts.store.Resolve(ts.ctx, []string{c.thumbprint})
	ts.Assert().NoError(err, "should be served from cache within the TTL")

	// After the TTL the file is re-read, so the removal takes effect.
	ts.now = ts.now.Add(2 * time.Hour)
	_, err = ts.store.Resolve(ts.ctx, []string{c.thumbprint})
	ts.Assert().ErrorIs(err, os.ErrNotExist)
}

func (ts *TrustedIssuerStoreTestSuite) TestInitializeTrustedIssuerStoreListsVerifiedPEMFiles() {
	a := newTestCert(ts.T(), certOpts{isCA: true})
	b := newTestCert(ts.T(), certOpts{isCA: true})
	writeTrustedIssuerCA(ts.T(), ts.dir, a)
	writeTrustedIssuerCA(ts.T(), ts.dir, b)
	writeFile(ts.T(), ts.dir, "README.md", []byte("ignored"))
	ts.Require().NoError(os.Mkdir(filepath.Join(ts.dir, "subdir"), 0o700))

	resolver, got, err := InitializeTrustedIssuerStore(ts.dir, 24*time.Hour)
	ts.Require().NoError(err)
	ts.Require().NotNil(resolver)
	ts.Require().Len(got, 2)
	for _, e := range got {
		ts.Assert().True(filepath.IsAbs(e.CertFile), "cert_file must be absolute, got %q", e.CertFile)
		ts.Assert().Equal(e.Name+".pem", filepath.Base(e.CertFile))
		ts.Assert().Contains([]string{a.thumbprint, b.thumbprint}, e.Name)
	}
	ts.Assert().Less(got[0].Name, got[1].Name, "entries are sorted by name")

	// Initialization primes the same private resolver returned to the provider.
	ts.Require().NoError(os.Remove(filepath.Join(ts.dir, a.thumbprint+".pem")))
	resolved, err := resolver.Resolve(ts.ctx, []string{a.thumbprint})
	ts.Require().NoError(err)
	ts.Assert().Contains(resolved, a.aki)
}

func (ts *TrustedIssuerStoreTestSuite) TestInitializeTrustedIssuerStoreFailsOnBadFile() {
	writeFile(ts.T(), ts.dir, "not-a-thumbprint.pem", []byte("x"))
	_, _, err := InitializeTrustedIssuerStore(ts.dir, 24*time.Hour)
	ts.Assert().ErrorIs(err, errInvalidThumbprint)
}

func (ts *TrustedIssuerStoreTestSuite) TestInitializeTrustedIssuerStoreFailsOnMissingDir() {
	missing := filepath.Join(ts.dir, "missing")
	resolver, _, err := InitializeTrustedIssuerStore(missing, 24*time.Hour)
	ts.Assert().NotNil(resolver)
	ts.Assert().ErrorIs(err, os.ErrNotExist)
}

func (ts *TrustedIssuerStoreTestSuite) TestInitializeTrustedIssuerStoreEmptyDir() {
	_, got, err := InitializeTrustedIssuerStore(ts.dir, 24*time.Hour)
	ts.Require().NoError(err)
	ts.Assert().Empty(got)
}

func (ts *TrustedIssuerStoreTestSuite) TestInitializeTrustedIssuerStoreRejectsDuplicateSKI() {
	a := newTestCert(ts.T(), certOpts{isCA: true, ski: []byte{9, 9, 9}})
	b := newTestCert(ts.T(), certOpts{isCA: true, ski: []byte{9, 9, 9}})
	writeTrustedIssuerCA(ts.T(), ts.dir, a)
	writeTrustedIssuerCA(ts.T(), ts.dir, b)

	_, _, err := InitializeTrustedIssuerStore(ts.dir, 24*time.Hour)
	ts.Assert().ErrorContains(err, "same subject key identifier")
}
