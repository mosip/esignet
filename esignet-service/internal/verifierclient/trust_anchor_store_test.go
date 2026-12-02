/*
 * This Source Code Form is subject to the terms of the Mozilla Public
 * License, v. 2.0. If a copy of the MPL was not distributed with this
 * file, You can obtain one at https://mozilla.org/MPL/2.0/.
 */

package verifierclient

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

type TrustAnchorStoreTestSuite struct {
	suite.Suite
	dir   string
	store *TrustAnchorStore
	now   time.Time
	ctx   context.Context
}

func TestTrustAnchorStoreTestSuite(t *testing.T) {
	suite.Run(t, new(TrustAnchorStoreTestSuite))
}

func (ts *TrustAnchorStoreTestSuite) SetupTest() {
	ts.dir = ts.T().TempDir()
	ts.now = time.Now()
	ts.store = NewTrustAnchorStore(ts.dir, 24*time.Hour)
	ts.store.now = func() time.Time { return ts.now }
	ts.ctx = context.Background()
}

func (ts *TrustAnchorStoreTestSuite) TestResolveReturnsCertsKeyedBySKI() {
	a := newTestCert(ts.T(), certOpts{isCA: true})
	b := newTestCert(ts.T(), certOpts{isCA: true})
	writeAnchor(ts.T(), ts.dir, a)
	writeAnchor(ts.T(), ts.dir, b)

	got, err := ts.store.Resolve(ts.ctx, []string{a.thumbprint, b.thumbprint})
	ts.Require().NoError(err)
	ts.Require().Len(got, 2)
	ts.Assert().Equal(a.der, got[a.aki].Raw)
	ts.Assert().Equal(b.der, got[b.aki].Raw)
}

func (ts *TrustAnchorStoreTestSuite) TestResolveUsesSubjectKeyIdExtension() {
	c := newTestCert(ts.T(), certOpts{isCA: true, ski: []byte{1, 2, 3}})
	writeAnchor(ts.T(), ts.dir, c)
	got, err := ts.store.Resolve(ts.ctx, []string{c.thumbprint})
	ts.Require().NoError(err)
	ts.Assert().Contains(got, "AQID") // base64url of 01 02 03
}

func (ts *TrustAnchorStoreTestSuite) TestSubjectKeyIDFallsBackToKeyHash() {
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

func (ts *TrustAnchorStoreTestSuite) TestResolveRejectsEmptyList() {
	_, err := ts.store.Resolve(ts.ctx, nil)
	ts.Assert().Error(err)
}

func (ts *TrustAnchorStoreTestSuite) TestResolveRejectsMalformedThumbprints() {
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

func (ts *TrustAnchorStoreTestSuite) TestResolveFailsWhenFileMissing() {
	c := newTestCert(ts.T(), certOpts{isCA: true})
	_, err := ts.store.Resolve(ts.ctx, []string{c.thumbprint})
	ts.Assert().ErrorIs(err, os.ErrNotExist)
}

func (ts *TrustAnchorStoreTestSuite) TestResolveFailsWhenContentDoesNotMatchName() {
	a := newTestCert(ts.T(), certOpts{isCA: true})
	b := newTestCert(ts.T(), certOpts{isCA: true})
	writeFile(ts.T(), ts.dir, a.thumbprint+".pem", b.pem()) // swapped content

	_, err := ts.store.Resolve(ts.ctx, []string{a.thumbprint})
	ts.Assert().ErrorContains(err, "does not match")
}

func (ts *TrustAnchorStoreTestSuite) TestResolveFailsForNonPEM() {
	c := newTestCert(ts.T(), certOpts{isCA: true})
	writeFile(ts.T(), ts.dir, c.thumbprint+".pem", []byte("not a pem"))

	_, err := ts.store.Resolve(ts.ctx, []string{c.thumbprint})
	ts.Assert().ErrorContains(err, "not a PEM CERTIFICATE")
}

func (ts *TrustAnchorStoreTestSuite) TestResolveFailsForNonCA() {
	c := newTestCert(ts.T(), certOpts{isCA: false})
	writeAnchor(ts.T(), ts.dir, c)

	_, err := ts.store.Resolve(ts.ctx, []string{c.thumbprint})
	ts.Assert().ErrorContains(err, "not a CA")
}

func (ts *TrustAnchorStoreTestSuite) TestResolveSkipsExpiredAnchorDuringRotation() {
	expired := newTestCert(ts.T(), certOpts{isCA: true,
		notBefore: ts.now.Add(-48 * time.Hour), notAfter: ts.now.Add(-time.Hour)})
	current := newTestCert(ts.T(), certOpts{isCA: true})
	writeAnchor(ts.T(), ts.dir, expired)
	writeAnchor(ts.T(), ts.dir, current)

	got, err := ts.store.Resolve(ts.ctx, []string{expired.thumbprint, current.thumbprint})
	ts.Require().NoError(err)
	ts.Assert().Len(got, 1)
	ts.Assert().Contains(got, current.aki)
}

func (ts *TrustAnchorStoreTestSuite) TestResolveFailsWhenAllAnchorsExpired() {
	expired := newTestCert(ts.T(), certOpts{isCA: true,
		notBefore: ts.now.Add(-48 * time.Hour), notAfter: ts.now.Add(-time.Hour)})
	writeAnchor(ts.T(), ts.dir, expired)

	_, err := ts.store.Resolve(ts.ctx, []string{expired.thumbprint})
	ts.Assert().ErrorIs(err, errNoUsableTrustAnchor)
}

func (ts *TrustAnchorStoreTestSuite) TestResolveRejectsDuplicateSKI() {
	a := newTestCert(ts.T(), certOpts{isCA: true, ski: []byte{9, 9, 9}})
	b := newTestCert(ts.T(), certOpts{isCA: true, ski: []byte{9, 9, 9}})
	writeAnchor(ts.T(), ts.dir, a)
	writeAnchor(ts.T(), ts.dir, b)

	_, err := ts.store.Resolve(ts.ctx, []string{a.thumbprint, b.thumbprint})
	ts.Assert().ErrorContains(err, "same subject key identifier")
}

func (ts *TrustAnchorStoreTestSuite) TestResolveServesFromCacheUntilTTL() {
	c := newTestCert(ts.T(), certOpts{isCA: true})
	writeAnchor(ts.T(), ts.dir, c)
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

func (ts *TrustAnchorStoreTestSuite) TestEngineTrustedAnchorsListsVerifiedPEMFiles() {
	a := newTestCert(ts.T(), certOpts{isCA: true})
	b := newTestCert(ts.T(), certOpts{isCA: true})
	writeAnchor(ts.T(), ts.dir, a)
	writeAnchor(ts.T(), ts.dir, b)
	writeFile(ts.T(), ts.dir, "README.md", []byte("ignored"))
	ts.Require().NoError(os.Mkdir(filepath.Join(ts.dir, "subdir"), 0o700))

	got, err := ts.store.EngineTrustedAnchors()
	ts.Require().NoError(err)
	ts.Require().Len(got, 2)
	for _, e := range got {
		ts.Assert().True(filepath.IsAbs(e.CertFile), "cert_file must be absolute, got %q", e.CertFile)
		ts.Assert().Equal(e.Name+".pem", filepath.Base(e.CertFile))
		ts.Assert().Contains([]string{a.thumbprint, b.thumbprint}, e.Name)
	}
	ts.Assert().Less(got[0].Name, got[1].Name, "entries are sorted by name")
}

func (ts *TrustAnchorStoreTestSuite) TestEngineTrustedAnchorsFailsOnBadFile() {
	writeFile(ts.T(), ts.dir, "not-a-thumbprint.pem", []byte("x"))
	_, err := ts.store.EngineTrustedAnchors()
	ts.Assert().ErrorIs(err, errInvalidThumbprint)
}

func (ts *TrustAnchorStoreTestSuite) TestEngineTrustedAnchorsFailsOnMissingDir() {
	store := NewTrustAnchorStore(filepath.Join(ts.dir, "missing"), time.Hour)
	_, err := store.EngineTrustedAnchors()
	ts.Assert().ErrorIs(err, os.ErrNotExist)
}

func (ts *TrustAnchorStoreTestSuite) TestEngineTrustedAnchorsEmptyDir() {
	got, err := ts.store.EngineTrustedAnchors()
	ts.Require().NoError(err)
	ts.Assert().Empty(got)
}
