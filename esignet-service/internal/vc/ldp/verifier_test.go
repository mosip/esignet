/*
 * This Source Code Form is subject to the terms of the Mozilla Public
 * License, v. 2.0. If a copy of the MPL was not distributed with this
 * file, You can obtain one at https://mozilla.org/MPL/2.0/.
 */

package ldp

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/suite"
	"github.com/trustbloc/did-go/doc/did"
	"github.com/trustbloc/did-go/doc/ld/processor"
	ldproof "github.com/trustbloc/did-go/doc/ld/proof"
	"github.com/trustbloc/did-go/method/jwk"
	"github.com/trustbloc/did-go/method/key"
	"github.com/trustbloc/did-go/vdr"
	vdrapi "github.com/trustbloc/did-go/vdr/api"
	"github.com/trustbloc/kms-go/doc/util/fingerprint"
	"github.com/trustbloc/kms-go/spi/kms"
	"github.com/trustbloc/vc-go/crypto-ext/testutil"
	"github.com/trustbloc/vc-go/dataintegrity"
	"github.com/trustbloc/vc-go/dataintegrity/suite/eddsa2022"
	"github.com/trustbloc/vc-go/proof/creator"
	"github.com/trustbloc/vc-go/proof/ldproofs/ed25519signature2020"
	"github.com/trustbloc/vc-go/verifiable"
	"github.com/trustbloc/vc-go/verifiable/lddocument"
)

// The sample tests run the credentials and presentations in testdata/ (see
// testdata/README.md) through vc-go offline: did:web documents are served
// from testdata/did and the contexts the samples use from testdata/contexts.
// Sample credentials are wrapped in a presentation signed by a test holder.
// The other tests sign their own credentials and presentations with vc-go.
//
// Tests named TestGap* pin down behaviour of vc-go that a server-side
// verifier must not have; see docs/openid4vp-ldp-vc-verification-vc-go.md.
// Each one fails once vc-go closes the gap.

const (
	contextExamplesV2 = "https://www.w3.org/ns/credentials/examples/v2"
	contextEd25519    = "https://w3id.org/security/suites/ed25519-2020/v1"
	testChallenge     = "n-0S6_WzA2Mj"
	testDomain        = "x509_san_dns:verifier.example.org"
	testContextsDir   = "testdata/contexts"
)

type LDPVerifierTestSuite struct {
	suite.Suite
	ctx  context.Context
	web  *fixtureVDR
	dids vdrapi.Registry
	v    *Verifier
}

func TestLDPVerifierTestSuite(t *testing.T) {
	suite.Run(t, new(LDPVerifierTestSuite))
}

func (ts *LDPVerifierTestSuite) SetupSuite() {
	ts.ctx = context.Background()
	ts.web = ts.webDIDs()
	ts.dids = vdr.New(vdr.WithVDR(key.New()), vdr.WithVDR(jwk.New()), vdr.WithVDR(ts.web))
	ts.v = ts.newVerifier(Config{})
}

// newVerifier builds a Verifier over the test contexts and DID documents. It
// trusts any issuer unless cfg lists TrustedIssuers.
func (ts *LDPVerifierTestSuite) newVerifier(cfg Config) *Verifier {
	cfg.ContextsDir = testContextsDir
	cfg.DIDResolver = ts.dids
	cfg.TrustAnyIssuer = cfg.TrustedIssuers == nil
	v, err := New(cfg)
	ts.Require().NoError(err)
	return v
}

// verify runs VerifyPresentation with the test challenge and domain.
func (ts *LDPVerifierTestSuite) verify(v *Verifier, vp []byte) (*PresentationResult, error) {
	return v.VerifyPresentation(ts.ctx, vp, testChallenge, testDomain)
}

func (ts *LDPVerifierTestSuite) TestVerifyPresentationSucceeds() {
	issuer, holder := ts.newKey(), ts.newKey()
	res, err := ts.verify(ts.v, ts.presentation(holder, testChallenge, testDomain, ts.credential(issuer, holder.did, nil)))
	ts.Require().NoError(err)
	ts.Equal(FormatLDPVC, res.Format)
	ts.Equal(holder.did, res.Holder)
	ts.Equal(map[string]any{"id": holder.did, "alumniOf": "The School of Examples"}, res.Claims)
	ts.Require().NotNil(res.Created)
	ts.WithinDuration(time.Now(), *res.Created, time.Minute)
}

// Claims of every credential are merged.
func (ts *LDPVerifierTestSuite) TestVerifyPresentationMergesClaims() {
	issuer, holder := ts.newKey(), ts.newKey()
	vp := ts.presentation(holder, testChallenge, testDomain,
		ts.credentialWithClaim(issuer, holder.did, "degree", "BSc"),
		ts.credentialWithClaim(issuer, holder.did, "graduated", "2020"))
	res, err := ts.verify(ts.v, vp)
	ts.Require().NoError(err)
	ts.Equal(map[string]any{"id": holder.did, "alumniOf": "The School of Examples", "degree": "BSc", "graduated": "2020"},
		res.Claims)
}

// A claim two credentials give different values is ambiguous.
func (ts *LDPVerifierTestSuite) TestConflictingClaimsRejected() {
	issuer, holder := ts.newKey(), ts.newKey()
	vp := ts.presentation(holder, testChallenge, testDomain,
		ts.credential(issuer, holder.did, nil),
		ts.credentialWithClaim(issuer, holder.did, "alumniOf", "Another School"))
	_, err := ts.verify(ts.v, vp)
	ts.ErrorIs(err, ErrConflictingClaims)
	ts.ErrorContains(err, `credential 1: "alumniOf"`)
}

func (ts *LDPVerifierTestSuite) TestVerifyPresentationRequiresChallengeAndDomain() {
	issuer, holder := ts.newKey(), ts.newKey()
	vp := ts.presentation(holder, testChallenge, testDomain, ts.credential(issuer, holder.did, nil))
	for _, args := range [][2]string{{"", testDomain}, {testChallenge, ""}} {
		_, err := ts.v.VerifyPresentation(ts.ctx, vp, args[0], args[1])
		ts.ErrorIs(err, ErrInvalidRequest)
	}
}

func (ts *LDPVerifierTestSuite) TestNewRequiresIssuerTrust() {
	_, err := New(Config{ContextsDir: testContextsDir})
	ts.ErrorContains(err, "TrustedIssuers is empty")
}

// The error names the cause, not the errors of the enveloped and CWT parsers
// vc-go also tries.
func (ts *LDPVerifierTestSuite) TestTamperedPresentationFails() {
	issuer, holder := ts.newKey(), ts.newKey()
	vp := bytes.Replace(ts.presentation(holder, testChallenge, testDomain, ts.credential(issuer, holder.did, nil)),
		[]byte(testChallenge), []byte("another-challenge"), 1)
	_, err := ts.verify(ts.v, vp)
	ts.ErrorIs(err, ErrInvalidPresentation)
	ts.ErrorContains(err, "invalid signature")
	ts.NotContains(err.Error(), "envelopedCredential")
	ts.NotContains(err.Error(), "hex string")
}

// The proof of every embedded credential is checked.
func (ts *LDPVerifierTestSuite) TestTamperedCredentialFails() {
	issuer, holder := ts.newKey(), ts.newKey()
	vc := bytes.Replace(ts.credential(issuer, holder.did, nil), []byte("The School of Examples"), []byte("Another School"), 1)
	_, err := ts.verify(ts.v, ts.presentation(holder, testChallenge, testDomain, vc))
	ts.ErrorIs(err, ErrInvalidCredential)
	ts.ErrorContains(err, "credential 0")
	ts.ErrorContains(err, "invalid signature")
}

// Anything but a JSON-LD presentation with a holder and one proof, carrying
// JSON-LD credentials with one proof each, is rejected before vc-go parses it.
func (ts *LDPVerifierTestSuite) TestMalformedPresentationsRejected() {
	issuer, holder := ts.newKey(), ts.newKey()
	valid := ts.presentation(holder, testChallenge, testDomain, ts.credential(issuer, holder.did, nil))
	edit := func(mutate func(vp, vc map[string]any)) []byte {
		var vp map[string]any
		ts.Require().NoError(json.Unmarshal(valid, &vp))
		mutate(vp, vp["verifiableCredential"].([]any)[0].(map[string]any))
		raw, err := json.Marshal(vp)
		ts.Require().NoError(err)
		return raw
	}
	const jwt = "eyJhbGciOiJFZERTQSJ9.e30.c2ln"
	deep := strings.Repeat("[", maxJSONDepth+1) + strings.Repeat("]", maxJSONDepth+1)
	for name, tc := range map[string]struct {
		raw  []byte
		want string
	}{
		"JWT":         {[]byte(jwt), "not JSON"},
		"JSON string": {[]byte(`"` + jwt + `"`), "not a JSON object"},
		"array":       {[]byte(`[]`), "not a JSON object"},
		"too deep":    {[]byte(deep), "nested deeper than 32"},
		"no @context": {edit(func(vp, _ map[string]any) { delete(vp, "@context") }), "no @context"},
		"not a presentation": {edit(func(vp, _ map[string]any) { vp["type"] = "Presentation" }),
			"type is not VerifiablePresentation"},
		"enveloped presentation": {edit(func(vp, _ map[string]any) {
			vp["type"] = []any{verifiable.VPType, verifiable.VPEnvelopedType}
		}), "EnvelopedVerifiablePresentation is not supported"},
		"no proof": {edit(func(vp, _ map[string]any) { delete(vp, "proof") }), "0 proofs, want 1"},
		"two proofs": {edit(func(vp, _ map[string]any) { vp["proof"] = []any{vp["proof"], vp["proof"]} }),
			"2 proofs, want 1"},
		"no holder":      {edit(func(vp, _ map[string]any) { delete(vp, "holder") }), "no holder"},
		"no credentials": {edit(func(vp, _ map[string]any) { vp["verifiableCredential"] = []any{} }), "no credentials"},
		"JWT credential": {edit(func(vp, _ map[string]any) { vp["verifiableCredential"] = []any{jwt} }),
			"credential 0 is not a JSON-LD object"},
		"credential without proof": {edit(func(_, vc map[string]any) { delete(vc, "proof") }),
			"credential 0: 0 proofs, want 1"},
		"enveloped credential": {edit(func(_, vc map[string]any) {
			vc["type"] = []any{verifiable.VCType, verifiable.VCEnvelopedType}
		}), "credential 0: EnvelopedVerifiableCredential is not supported"},
	} {
		ts.Run(name, func() {
			_, err := ts.verify(ts.v, tc.raw)
			ts.ErrorIs(err, ErrMalformed)
			ts.ErrorContains(err, tc.want)
		})
	}
}

func (ts *LDPVerifierTestSuite) TestPresentationLimits() {
	issuer, holder := ts.newKey(), ts.newKey()
	vp := ts.presentation(holder, testChallenge, testDomain,
		ts.credential(issuer, holder.did, nil), ts.credential(issuer, holder.did, nil))

	_, err := ts.verify(ts.newVerifier(Config{MaxPresentationSize: len(vp) - 1}), vp)
	ts.ErrorIs(err, ErrMalformed)
	ts.ErrorContains(err, "larger than")

	_, err = ts.verify(ts.newVerifier(Config{MaxCredentials: 1}), vp)
	ts.ErrorIs(err, ErrMalformed)
	ts.ErrorContains(err, "more than 1 credentials")

	_, err = ts.verify(ts.newVerifier(Config{MaxPresentationSize: len(vp), MaxCredentials: 2}), vp)
	ts.NoError(err)
}

// Challenge and domain are enforced on Linked Data presentation proofs too;
// vc-go checks them on Data Integrity proofs only
// (TestDataIntegrityChallengeEnforced).
func (ts *LDPVerifierTestSuite) TestChallengeAndDomainEnforced() {
	issuer, holder := ts.newKey(), ts.newKey()
	vp := ts.presentation(holder, testChallenge, testDomain, ts.credential(issuer, holder.did, nil))
	for name, args := range map[string][2]string{
		"challenge": {"another-challenge", testDomain},
		"domain":    {testChallenge, "another-domain"},
	} {
		ts.Run(name, func() {
			_, err := ts.v.VerifyPresentation(ts.ctx, vp, args[0], args[1])
			ts.ErrorIs(err, ErrRequestBinding)
		})
	}
}

// The presentation proof must be an authentication proof and a credential
// proof an assertionMethod one, each by a key its DID lists under that
// relationship. vc-go checks this for Data Integrity proofs only.
func (ts *LDPVerifierTestSuite) TestProofPurposeEnforced() {
	issuer, holder := ts.newKey(), ts.newKey()
	ts.Run("presentation proof for assertionMethod", func() {
		vp := ts.signLinkedData(holder, ts.presentationDoc(holder.did, ts.credential(issuer, holder.did, nil)),
			testChallenge, testDomain, proofPurposeAssertionMethod)
		_, err := ts.verify(ts.v, vp)
		ts.ErrorIs(err, ErrProofPurpose)
		ts.ErrorContains(err, `proofPurpose "assertionMethod", want "authentication"`)
	})
	ts.Run("Linked Data credential proof for authentication", func() {
		vc := ts.ldCredential(issuer, holder.did, proofPurposeAuthentication)
		_, err := ts.verify(ts.v, ts.presentation(holder, testChallenge, testDomain, vc))
		ts.ErrorIs(err, ErrProofPurpose)
		ts.ErrorContains(err, `credential 0: proofPurpose "authentication", want "assertionMethod"`)
	})
	ts.Run("Linked Data credential proof for assertionMethod", func() {
		vc := ts.ldCredential(issuer, holder.did, proofPurposeAssertionMethod)
		_, err := ts.verify(ts.v, ts.presentation(holder, testChallenge, testDomain, vc))
		ts.NoError(err)
	})
	// vc-go checks the purpose of Data Integrity proofs itself.
	ts.Run("Data Integrity credential proof for authentication", func() {
		vc := ts.signedCredential(issuer, holder.did, proofPurposeAuthentication, nil, nil)
		_, err := ts.verify(ts.v, ts.presentation(holder, testChallenge, testDomain, vc))
		ts.ErrorIs(err, ErrInvalidCredential)
		ts.ErrorContains(err, "data integrity proof does not match expected purpose")
	})
	ts.Run("key not listed for authentication", func() {
		webHolder := ts.webKey("did:web:assertion-only.example", did.AssertionMethod)
		vp := ts.presentation(webHolder, testChallenge, testDomain, ts.credential(issuer, webHolder.did, nil))
		_, err := ts.verify(ts.v, vp)
		ts.ErrorIs(err, ErrProofPurpose)
		ts.ErrorContains(err, "is not an authentication key of did:web:assertion-only.example")
	})
}

// The presentation must be signed by its holder, and every credential must be
// about the holder.
func (ts *LDPVerifierTestSuite) TestHolderBindingEnforced() {
	issuer, holder, other := ts.newKey(), ts.newKey(), ts.newKey()
	ts.Run("subject is not the holder", func() {
		vp := ts.presentation(holder, testChallenge, testDomain, ts.credential(issuer, other.did, nil))
		_, err := ts.verify(ts.v, vp)
		ts.ErrorIs(err, ErrHolderBinding)
	})
	ts.Run("subject has no id", func() {
		vc := ts.credential(issuer, holder.did, func(vc map[string]any) {
			delete(vc["credentialSubject"].(map[string]any), "id")
		})
		_, err := ts.verify(ts.v, ts.presentation(holder, testChallenge, testDomain, vc))
		ts.ErrorIs(err, ErrHolderBinding)
	})
	ts.Run("holder did not sign", func() {
		vp := ts.signLinkedData(holder, ts.presentationDoc(other.did, ts.credential(issuer, other.did, nil)),
			testChallenge, testDomain, proofPurposeAuthentication)
		_, err := ts.verify(ts.v, vp)
		ts.ErrorIs(err, ErrHolderBinding)
	})
}

func (ts *LDPVerifierTestSuite) TestValidityPeriodEnforced() {
	issuer, holder := ts.newKey(), ts.newKey()
	for name, tc := range map[string]struct {
		field, value string
		want         error
	}{
		"expired":       {"validUntil", "2026-02-01T00:00:00Z", ErrCredentialExpired},
		"not yet valid": {"validFrom", "2099-01-01T00:00:00Z", ErrCredentialNotYetValid},
	} {
		ts.Run(name, func() {
			vc := ts.credential(issuer, holder.did, func(vc map[string]any) { vc[tc.field] = tc.value })
			_, err := ts.verify(ts.v, ts.presentation(holder, testChallenge, testDomain, vc))
			ts.ErrorIs(err, tc.want)
		})
	}
}

// Validity periods are checked against Config.Now, within Config.ClockSkew.
func (ts *LDPVerifierTestSuite) TestValidityPeriodClock() {
	issuer, holder := ts.newKey(), ts.newKey()
	until := time.Date(2027, 6, 1, 0, 0, 0, 0, time.UTC)
	vc := ts.credential(issuer, holder.did, func(vc map[string]any) { vc["validUntil"] = until.Format(time.RFC3339) })
	for name, tc := range map[string]struct {
		now  time.Time
		skew time.Duration
		want error
	}{
		"before":          {now: until.Add(-time.Hour)},
		"within skew":     {now: until.Add(30 * time.Second)},
		"past skew":       {now: until.Add(2 * time.Minute), want: ErrCredentialExpired},
		"within set skew": {now: until.Add(time.Hour), skew: 2 * time.Hour},
	} {
		ts.Run(name, func() {
			v := ts.newVerifier(Config{Now: func() time.Time { return tc.now }, ClockSkew: tc.skew})
			_, err := ts.verify(v, ts.presentationAt(holder, tc.now, vc))
			if tc.want == nil {
				ts.NoError(err)
				return
			}
			ts.ErrorIs(err, tc.want)
		})
	}
}

// The presentation proof must have been created at most Config.MaxProofAge
// before Config.Now and not after it, within Config.ClockSkew. vc-go doesn't
// bound created.
func (ts *LDPVerifierTestSuite) TestProofFreshnessEnforced() {
	issuer, holder := ts.newKey(), ts.newKey()
	vc := ts.credential(issuer, holder.did, nil)
	now := time.Now().Truncate(time.Second)
	for name, tc := range map[string]struct {
		age    time.Duration // of the proof at now
		maxAge time.Duration
		want   string
	}{
		"fresh":                      {age: time.Minute},
		"past max age, within skew":  {age: 5*time.Minute + 30*time.Second},
		"past max age and skew":      {age: 7 * time.Minute, want: "is older than 5m0s"},
		"within set max age":         {age: time.Hour, maxAge: 2 * time.Hour},
		"in the future, within skew": {age: -30 * time.Second},
		"in the future, past skew":   {age: -2 * time.Minute, want: "is in the future"},
	} {
		ts.Run(name, func() {
			v := ts.newVerifier(Config{Now: func() time.Time { return now }, MaxProofAge: tc.maxAge})
			_, err := ts.verify(v, ts.presentationAt(holder, now.Add(-tc.age), vc))
			if tc.want == "" {
				ts.NoError(err)
				return
			}
			ts.ErrorIs(err, ErrProofTime)
			ts.ErrorContains(err, tc.want)
		})
	}
	// vc-go requires created on Linked Data proofs, and its VCDM 2.0 schema
	// on every presentation proof, so these can't be signed.
	ts.Run("no created", func() {
		_, err := ts.v.checkFreshness(verifiable.Proof{})
		ts.EqualError(err, "no created")
	})
	ts.Run("created not a time", func() {
		_, err := ts.v.checkFreshness(verifiable.Proof{"created": "yesterday"})
		ts.ErrorContains(err, "created yesterday")
	})
}

// A proof's expires is checked against Config.Now, within Config.ClockSkew.
// vc-go checks it on Data Integrity proofs only, against time.Now with no
// skew.
func (ts *LDPVerifierTestSuite) TestProofExpiryEnforced() {
	issuer, holder := ts.newKey(), ts.newKey()
	expires := time.Now().Add(time.Hour).Truncate(time.Second)
	expiring := ts.signedCredential(issuer, holder.did, proofPurposeAssertionMethod, &expires, nil)
	plain := ts.credential(issuer, holder.did, nil)
	for name, tc := range map[string]struct {
		now  time.Time
		want bool
	}{
		"before":      {now: expires.Add(-time.Minute)},
		"within skew": {now: expires.Add(30 * time.Second)},
		"past skew":   {now: expires.Add(2 * time.Minute), want: true},
	} {
		v := ts.newVerifier(Config{Now: func() time.Time { return tc.now }})
		check := func(err error, where string) {
			if !tc.want {
				ts.NoError(err)
				return
			}
			ts.ErrorIs(err, ErrProofTime)
			ts.ErrorContains(err, where+": expired at")
		}
		ts.Run("credential proof "+name, func() {
			_, err := ts.verify(v, ts.presentationAt(holder, tc.now, expiring))
			check(err, "credential 0")
		})
		ts.Run("presentation proof "+name, func() {
			_, err := ts.verify(v, ts.withProofExpires(ts.presentationAt(holder, tc.now, plain), expires))
			check(err, "presentation")
		})
	}
}

// A credential naming one issuer and signed by another DID's key is rejected.
// vc-go accepts it when the proof is a Data Integrity one.
func (ts *LDPVerifierTestSuite) TestIssuerKeyControlEnforced() {
	issuer, other, holder := ts.newKey(), ts.newKey(), ts.newKey()
	vc := ts.credential(other, holder.did, func(vc map[string]any) { vc["issuer"] = issuer.did })
	_, err := ts.verify(ts.v, ts.presentation(holder, testChallenge, testDomain, vc))
	ts.ErrorIs(err, ErrIssuerBinding)
}

func (ts *LDPVerifierTestSuite) TestTrustedIssuers() {
	issuer, other, holder := ts.newKey(), ts.newKey(), ts.newKey()
	v := ts.newVerifier(Config{TrustedIssuers: []string{issuer.did}})
	_, err := ts.verify(v, ts.presentation(holder, testChallenge, testDomain, ts.credential(issuer, holder.did, nil)))
	ts.NoError(err)
	_, err = ts.verify(v, ts.presentation(holder, testChallenge, testDomain, ts.credential(other, holder.did, nil)))
	ts.ErrorIs(err, ErrUntrustedIssuer)
}

// Each sample credential's result through VerifyPresentation, in a
// presentation signed by a test holder. None passes: the W3C vectors' proofs
// verify, but their issuer is an https URL while their key is a did:key.
//
// The other samples (the MOSIP status credentials and lists, the RsaSignature2018
// ones, Ed25519Signature2018SignedVC-https) cannot be put in a presentation at
// all: their proofs are invalid RDF under their own @context, so vc-go fails
// to canonicalize, and so to sign or verify, any presentation carrying them
// ("invalid JSON-LD context"). TestSampleCredentialProofs covers them.
func (ts *LDPVerifierTestSuite) TestSampleCredentials() {
	holder := ts.newKey()
	for name, want := range map[string]string{
		"ldp_vc/ES256KSignedMockVC.json":                  "JSON-LD doc has different structure after compaction",
		"ldp_vc/ES256SignedVC.json":                       "unsupported encoding",
		"ldp_vc/Ed25519Signature2018SignedVC-did.json":    "DID does not exist",
		"ldp_vc/Ed25519Signature2020SignedSunbirdVC.json": "DID does not exist",
		"ldp_vc/InvalidDidUrlSunbirdVC.json":              "DID does not exist",
		"ldp_vc/invalidVC.json":                           "credential 0: no @context",
		"w3c/eddsa-rdfc-2022-signed.json":                 ErrIssuerBinding.Error(),
		"w3c/ecdsa-rdfc-2019-p256-signed.json":            ErrIssuerBinding.Error(),
	} {
		ts.Run(name, func() {
			_, err := ts.verify(ts.v, ts.presentation(holder, testChallenge, testDomain, ts.fixture(name)))
			ts.ErrorContains(err, want)
		})
	}
}

// The proof check alone, with structural and JSON-LD validation off, shows
// which sample credentials vc-go can verify at all.
func (ts *LDPVerifierTestSuite) TestSampleCredentialProofs() {
	for name, want := range map[string]string{
		"ldp_vc/ES256KSignedMockVC.json": "",
		// EcdsaSecp256r1Signature2019 is not a vc-go suite.
		"ldp_vc/ES256SignedVC.json": "unsupported encoding",
		// did-go rejects the issuer DID documents (TestGapDIDDocumentsRejected),
		// so the DIDs do not resolve.
		"ldp_vc/Ed25519Signature2018SignedVC-did.json":    "DID does not exist",
		"ldp_vc/Ed25519Signature2020SignedSunbirdVC.json": "DID does not exist",
		"ldp_vc/InvalidDidUrlSunbirdVC.json":              "DID does not exist",
		// Proof options are canonicalized under the document @context only.
		// These issuers sign them under the suite context, which the
		// document does not include, so canonicalization yields invalid RDF.
		"ldp_vc/Ed25519Signature2018SignedVC-https.json": "invalid JSON-LD context",
		"ldp_vc/mosipStatusVC.json":                      "invalid JSON-LD context",
		"ldp_vc/mosipRevokedStatusList.json":             "invalid JSON-LD context",
		"ldp_vc/mosipUnrevokedStatusList.json":           "invalid JSON-LD context",
		"ldp_vc/PS256SignedMosipVC.json":                 "unsupported proof type: RsaSignature2018",
		"ldp_vc/RS256SignedMosipVC.json":                 "unsupported proof type: RsaSignature2018",
		"w3c/eddsa-rdfc-2022-signed.json":                "",
		"w3c/ecdsa-rdfc-2019-p256-signed.json":           "",
	} {
		ts.Run(name, func() {
			_, err := verifiable.ParseCredential(ts.fixture(name),
				verifiable.WithProofChecker(ts.v.proofs),
				verifiable.WithJSONLDDocumentLoader(ts.v.loader),
				verifiable.WithDataIntegrityVerifier(ts.v.integrity),
				verifiable.WithCredDisableValidation(),
			)
			if want == "" {
				ts.NoError(err)
				return
			}
			ts.ErrorContains(err, want)
		})
	}
}

func (ts *LDPVerifierTestSuite) TestSamplePresentations() {
	for name, want := range map[string]string{
		// The Inji wallet omits the optional proof created; vc-go requires it.
		"vp/ES256AlgorithmVP.json":                    `parsing time "Z"`,
		"vp/ES256KAlgorithmVP.json":                   `parsing time "Z"`,
		"vp/JsonWebSignature2020SignedVP-didJws.json": "JSON-LD doc has different structure after compaction",
		"vp/InvalidJWKHolderBindingVP.json":           "JSON-LD doc has different structure after compaction",
		"vp/Ed25519Signature2020SignedVP-didKey.json": "invalid JSON-LD context",
		"vp/crossMethodBindingVP.json":                "invalid JSON-LD context",
		"vp/InvalidHolderBindingVP.json":              "ed25519: invalid signature",
		"vp/EmptyVerifiableCredentialVP.json":         "ldp: malformed presentation: no credentials",
		"vp/vpWithMissingVerifiableCredential.json":   "ldp: malformed presentation: no credentials",
		"vp/VPWithMissingHolder.json":                 "ldp: malformed presentation: no holder",
		"vp/VPWithSubjectMissingId.json":              "ldp: malformed presentation: no @context",
		"vp/VPWithEmptySubject.json":                  "ldp: malformed presentation: no @context",
	} {
		ts.Run(name, func() {
			_, err := ts.verify(ts.v, ts.fixture(name))
			ts.ErrorContains(err, want)
		})
	}
}

const w3cVectorDomain = "https://verifier.example/openid4vp"

var w3cPresentationVectors = []string{
	"w3c/eddsa-rdfc-2022-presentation.json",
	"w3c/ecdsa-rdfc-2019-p256-presentation.json",
}

// Challenge and domain are enforced on Data Integrity presentation proofs.
func (ts *LDPVerifierTestSuite) TestDataIntegrityChallengeEnforced() {
	for _, name := range w3cPresentationVectors {
		ts.Run(name, func() {
			_, err := ts.v.VerifyPresentation(ts.ctx, ts.fixture(name), "another-challenge", w3cVectorDomain)
			ts.ErrorContains(err, "data integrity proof has invalid challenge")
		})
	}
}

// The W3C Data Integrity presentation vectors' proofs verify, but vc-go's
// VCDM 2.0 presentation schema requires proof.created, which Data Integrity
// makes optional and the vectors omit.
func (ts *LDPVerifierTestSuite) TestGapPresentationProofCreatedRequired() {
	for _, name := range w3cPresentationVectors {
		ts.Run(name, func() {
			_, err := ts.v.VerifyPresentation(ts.ctx, ts.fixture(name), testChallenge, w3cVectorDomain)
			ts.ErrorContains(err, "proof: created is required")
		})
	}
}

// verifiable.ParsePresentation alone accepts a presentation whose embedded
// credential has a broken proof; VerifyPresentation checks it itself
// (TestTamperedCredentialFails).
func (ts *LDPVerifierTestSuite) TestGapParsePresentationSkipsCredentialProofs() {
	issuer, holder := ts.newKey(), ts.newKey()
	vc := bytes.Replace(ts.credential(issuer, holder.did, nil), []byte("The School of Examples"), []byte("Another School"), 1)
	_, err := verifiable.ParsePresentation(ts.presentation(holder, testChallenge, testDomain, vc),
		verifiable.WithPresProofChecker(ts.v.proofs),
		verifiable.WithPresJSONLDDocumentLoader(ts.v.loader),
		verifiable.WithPresDataIntegrityVerifier(ts.v.integrity),
	)
	ts.NoError(err)
}

// vc-go neither signs nor checks a Linked Data proof's expires: an expired
// one can be added to, or removed from, a signed presentation, and it still
// verifies. VerifyPresentation checks it (TestProofExpiryEnforced), but can't
// tell that it was removed.
func (ts *LDPVerifierTestSuite) TestGapLinkedDataProofExpiresUnsigned() {
	issuer, holder := ts.newKey(), ts.newKey()
	vp := ts.presentation(holder, testChallenge, testDomain, ts.credential(issuer, holder.did, nil))
	_, err := verifiable.ParsePresentation(ts.withProofExpires(vp, time.Now().Add(-time.Hour)),
		verifiable.WithPresProofChecker(ts.v.proofs),
		verifiable.WithPresJSONLDDocumentLoader(ts.v.loader),
	)
	ts.NoError(err)
}

func (ts *LDPVerifierTestSuite) TestGapDIDDocumentsRejected() {
	for name, want := range map[string]string{
		"did/didEck1Key.json": "",
		// alsoKnownAs holds values that are not URIs.
		"did/didEdPublicKey.json": "alsoKnownAs.0: Does not match format 'uri'",
		"did/didMosipKey.json":    "alsoKnownAs.0: Does not match format 'uri'",
		// assertionMethod/authentication list the DID itself.
		"did/didMockKey.json": "does not exist in did doc verification method",
		"did/didEcr1Key.json": "does not exist in did doc verification method",
	} {
		ts.Run(name, func() {
			_, err := did.ParseDocument(ts.fixture(name))
			if want == "" {
				ts.NoError(err)
				return
			}
			ts.ErrorContains(err, want)
		})
	}
}

type testKey struct {
	priv       ed25519.PrivateKey
	did, keyID string
}

func (ts *LDPVerifierTestSuite) newKey() testKey {
	pub, priv, err := ed25519.GenerateKey(nil)
	ts.Require().NoError(err)
	didKey, keyID := fingerprint.CreateDIDKey(pub)
	return testKey{priv: priv, did: didKey, keyID: keyID}
}

// webKey returns a key of a new did:web DID, served by ts.web, whose document
// lists it under rel only.
func (ts *LDPVerifierTestSuite) webKey(id string, rel did.VerificationRelationship) testKey {
	pub, priv, err := ed25519.GenerateKey(nil)
	ts.Require().NoError(err)
	keyID := id + "#key-1"
	method := did.NewVerificationMethodFromBytes(keyID, "Ed25519VerificationKey2020", id, pub)
	doc := &did.Doc{ID: id, VerificationMethod: []did.VerificationMethod{*method}}
	ver := []did.Verification{{VerificationMethod: *method, Relationship: rel}}
	switch rel {
	case did.Authentication:
		doc.Authentication = ver
	case did.AssertionMethod:
		doc.AssertionMethod = ver
	default:
		ts.FailNow("unsupported relationship")
	}
	ts.web.docs[id] = doc
	return testKey{priv: priv, did: id, keyID: keyID}
}

// credential returns a VCDM 2.0 credential from issuer about subject, secured
// with an eddsa-rdfc-2022 Data Integrity proof. mutate runs before signing.
func (ts *LDPVerifierTestSuite) credential(issuer testKey, subject string, mutate func(vc map[string]any)) []byte {
	return ts.signedCredential(issuer, subject, proofPurposeAssertionMethod, nil, mutate)
}

// credentialWithClaim returns a credential that also gives subject the claim
// name.
func (ts *LDPVerifierTestSuite) credentialWithClaim(issuer testKey, subject, name, value string) []byte {
	return ts.credential(issuer, subject, func(vc map[string]any) {
		vc["credentialSubject"].(map[string]any)[name] = value
	})
}

// credentialDoc returns an unsigned VCDM 2.0 credential from issuer about
// subject.
func credentialDoc(issuer testKey, subject string) map[string]any {
	return map[string]any{
		"@context":  []any{verifiable.V2ContextURI, contextExamplesV2},
		"id":        "urn:uuid:58172aac-d8ba-11ed-83dd-0b3aef56cc33",
		"type":      []any{"VerifiableCredential", "ExampleAlumniCredential"},
		"issuer":    issuer.did,
		"validFrom": "2026-01-01T00:00:00Z",
		"credentialSubject": map[string]any{
			"id":       subject,
			"alumniOf": "The School of Examples",
		},
	}
}

// ldCredential is credential secured with an Ed25519Signature2020 Linked
// Data proof for purpose instead.
func (ts *LDPVerifierTestSuite) ldCredential(issuer testKey, subject, purpose string) []byte {
	vc := credentialDoc(issuer, subject)
	vc["@context"] = append(vc["@context"].([]any), contextEd25519)
	return ts.signLinkedData(issuer, vc, "", "", purpose)
}

// signedCredential is credential with the proof purpose purpose, and a proof
// expiring at expires unless it is nil.
func (ts *LDPVerifierTestSuite) signedCredential(issuer testKey, subject, purpose string, expires *time.Time,
	mutate func(vc map[string]any)) []byte {
	vc := credentialDoc(issuer, subject)
	if mutate != nil {
		mutate(vc)
	}
	raw, err := json.Marshal(vc)
	ts.Require().NoError(err)
	cred, err := verifiable.ParseCredential(raw, verifiable.WithDisabledProofCheck(), verifiable.WithCredDisableValidation())
	ts.Require().NoError(err)
	signer, err := dataintegrity.NewSigner(&dataintegrity.Options{DIDResolver: ts.dids},
		eddsa2022.NewSignerInitializer(&eddsa2022.SignerInitializerOptions{
			LDDocumentLoader: ts.v.loader,
			SignerGetter:     eddsa2022.WithStaticSigner(testutil.NewEd25519Signer(issuer.priv)),
		}))
	ts.Require().NoError(err)
	created := time.Now().UTC()
	ts.Require().NoError(cred.AddDataIntegrityProof(&verifiable.DataIntegrityProofContext{
		SigningKeyID: issuer.keyID,
		ProofPurpose: purpose,
		CryptoSuite:  eddsa2022.SuiteType,
		Created:      &created,
		Expires:      expires,
	}, signer))
	raw, err = cred.MarshalJSON()
	ts.Require().NoError(err)
	return raw
}

// presentation returns a VCDM 2.0 presentation from holder carrying vcs as
// they are, secured with an Ed25519Signature2020 authentication proof bound
// to challenge and domain.
func (ts *LDPVerifierTestSuite) presentation(holder testKey, challenge, domain string, vcs ...[]byte) []byte {
	return ts.signLinkedData(holder, ts.presentationDoc(holder.did, vcs...), challenge, domain,
		proofPurposeAuthentication)
}

// presentationAt is presentation bound to the test challenge and domain, with
// a proof created at created.
func (ts *LDPVerifierTestSuite) presentationAt(holder testKey, created time.Time, vcs ...[]byte) []byte {
	return ts.signLinkedDataAt(holder, ts.presentationDoc(holder.did, vcs...), created, testChallenge, testDomain,
		proofPurposeAuthentication)
}

// presentationDoc returns an unsigned VCDM 2.0 presentation from holder
// carrying vcs as they are.
func (ts *LDPVerifierTestSuite) presentationDoc(holder string, vcs ...[]byte) map[string]any {
	creds := make([]any, 0, len(vcs))
	for _, raw := range vcs {
		var vc map[string]any
		ts.Require().NoError(json.Unmarshal(raw, &vc))
		creds = append(creds, vc)
	}
	return map[string]any{
		"@context":             []any{verifiable.V2ContextURI, contextEd25519},
		"type":                 []any{verifiable.VPType},
		"holder":               holder,
		"verifiableCredential": creds,
	}
}

// signLinkedData secures doc with an Ed25519Signature2020 proof by signer
// for purpose, bound to challenge and domain (none when empty).
func (ts *LDPVerifierTestSuite) signLinkedData(signer testKey, doc map[string]any,
	challenge, domain, purpose string) []byte {
	return ts.signLinkedDataAt(signer, doc, time.Now(), challenge, domain, purpose)
}

// signLinkedDataAt is signLinkedData with a proof created at created.
func (ts *LDPVerifierTestSuite) signLinkedDataAt(signer testKey, doc map[string]any, created time.Time,
	challenge, domain, purpose string) []byte {
	created = created.UTC()
	docSigner := lddocument.NewDocumentSigner(creator.New(
		creator.WithLDProofType(ed25519signature2020.New(), testutil.NewEd25519Signer(signer.priv))))
	ts.Require().NoError(docSigner.Sign(&lddocument.SigningContext{
		SignatureType:           ed25519signature2020.ProofType,
		KeyType:                 kms.ED25519Type,
		SignatureRepresentation: ldproof.SignatureProofValue,
		Created:                 &created,
		VerificationMethod:      signer.keyID,
		Challenge:               challenge,
		Domain:                  domain,
		Purpose:                 purpose,
	}, doc, processor.WithDocumentLoader(ts.v.loader)))
	raw, err := json.Marshal(doc)
	ts.Require().NoError(err)
	return raw
}

// withProofExpires sets expires on the proof of a signed document after
// signing.
func (ts *LDPVerifierTestSuite) withProofExpires(signed []byte, expires time.Time) []byte {
	var doc map[string]any
	ts.Require().NoError(json.Unmarshal(signed, &doc))
	doc["proof"].([]any)[0].(map[string]any)["expires"] = expires.UTC().Format(time.RFC3339)
	raw, err := json.Marshal(doc)
	ts.Require().NoError(err)
	return raw
}

func (ts *LDPVerifierTestSuite) fixture(name string) []byte {
	b, err := os.ReadFile(filepath.Join("testdata", name))
	ts.Require().NoError(err)
	return b
}

// webDIDs serves the did:web documents in testdata/did that did-go parses
// (TestGapDIDDocumentsRejected lists those it does not), by their id.
func (ts *LDPVerifierTestSuite) webDIDs() *fixtureVDR {
	files, err := filepath.Glob(filepath.Join("testdata", "did", "did*.json"))
	ts.Require().NoError(err)
	docs := map[string]*did.Doc{}
	for _, f := range files {
		raw, err := os.ReadFile(f)
		ts.Require().NoError(err)
		if doc, err := did.ParseDocument(raw); err == nil {
			docs[doc.ID] = doc
		}
	}
	return &fixtureVDR{docs: docs}
}

// fixtureVDR is a did:web method serving fixed documents.
type fixtureVDR struct {
	docs map[string]*did.Doc
}

func (f *fixtureVDR) Read(id string, _ ...vdrapi.DIDMethodOption) (*did.DocResolution, error) {
	doc, ok := f.docs[id]
	if !ok {
		return nil, vdrapi.ErrNotFound
	}
	return &did.DocResolution{DIDDocument: doc}, nil
}

func (f *fixtureVDR) Create(*did.Doc, ...vdrapi.DIDMethodOption) (*did.DocResolution, error) {
	return nil, errors.ErrUnsupported
}

func (f *fixtureVDR) Accept(method string, _ ...vdrapi.DIDMethodOption) bool { return method == "web" }

func (f *fixtureVDR) Update(*did.Doc, ...vdrapi.DIDMethodOption) error { return errors.ErrUnsupported }

func (f *fixtureVDR) Deactivate(string, ...vdrapi.DIDMethodOption) error {
	return errors.ErrUnsupported
}

func (f *fixtureVDR) Close() error { return nil }
