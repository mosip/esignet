/*
 * This Source Code Form is subject to the terms of the Mozilla Public
 * License, v. 2.0. If a copy of the MPL was not distributed with this
 * file, You can obtain one at https://mozilla.org/MPL/2.0/.
 */

// Package ldp verifies W3C JSON-LD Verifiable Presentations, and the
// credentials they carry, secured with Linked Data or Data Integrity proofs
// (the OpenID4VP ldp_vc format) using github.com/trustbloc/vc-go.
//
// vc-go verifies the proofs and the data model. On top of that the package
// enforces what vc-go leaves out: the presentation's shape and size,
// challenge and domain on every presentation proof, proof purpose against the
// key's verification relationship, issuer control of the credential key,
// issuer trust, validity periods, proof freshness and expiry, and holder
// binding. did:web is not supported: a presentation naming a did:web holder,
// issuer or proof key is rejected before any DID is resolved, as is one
// naming a did:jwk whose JWK carries private key members. The gaps that remain are
// listed in docs/openid4vp-ldp-vc-verification-vc-go.md.
//
// The package knows nothing about OpenID4VP: the caller issues the nonce,
// picks the expected domain and matches the result against its request.
package ldp

import (
	"bytes"
	"cmp"
	"context"
	"embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"time"

	jsonld "github.com/piprate/json-gold/ld"
	"github.com/trustbloc/did-go/doc/did"
	ldcontext "github.com/trustbloc/did-go/doc/ld/context"
	"github.com/trustbloc/did-go/doc/ld/documentloader"
	ldstore "github.com/trustbloc/did-go/doc/ld/store"
	"github.com/trustbloc/did-go/legacy/mem"
	"github.com/trustbloc/did-go/method/jwk"
	"github.com/trustbloc/did-go/method/key"
	"github.com/trustbloc/did-go/vdr"
	vdrapi "github.com/trustbloc/did-go/vdr/api"
	"github.com/trustbloc/vc-go/dataintegrity"
	"github.com/trustbloc/vc-go/dataintegrity/suite/ecdsa2019"
	"github.com/trustbloc/vc-go/dataintegrity/suite/eddsa2022"
	"github.com/trustbloc/vc-go/proof/checker"
	"github.com/trustbloc/vc-go/proof/defaults"
	"github.com/trustbloc/vc-go/verifiable"
	"github.com/trustbloc/vc-go/vermethod"
)

const (
	// DefaultClockSkew applies when Config.ClockSkew is zero.
	DefaultClockSkew = time.Minute
	// DefaultMaxProofAge applies when Config.MaxProofAge is zero.
	DefaultMaxProofAge = 5 * time.Minute
	// DefaultMaxPresentationSize applies when Config.MaxPresentationSize is
	// zero.
	DefaultMaxPresentationSize = 1 << 20
	// DefaultMaxCredentials applies when Config.MaxCredentials is zero.
	DefaultMaxCredentials = 10
)

// maxJSONDepth caps the nesting of objects and arrays in a presentation.
const maxJSONDepth = 32

// FormatLDPVC is the OpenID4VP credential format of the presentations
// VerifyPresentation accepts.
const FormatLDPVC = "ldp_vc"

// ErrInvalidRequest is a caller error (empty challenge or domain), not a
// property of the presentation.
var ErrInvalidRequest = errors.New("ldp: challenge and domain are required")

// Every error VerifyPresentation returns for a rejected presentation wraps
// exactly one of these.
var (
	// ErrMalformed: not a single JSON-LD presentation, with a holder and one
	// proof, of JSON-LD credentials with one proof each, within the limits.
	ErrMalformed = errors.New("ldp: malformed presentation")
	// ErrInvalidPresentation: vc-go rejected the presentation (proof, JSON
	// schema, JSON-LD).
	ErrInvalidPresentation = errors.New("ldp: invalid presentation")
	// ErrRequestBinding: the presentation proof's challenge or domain is not
	// the expected one.
	ErrRequestBinding = errors.New("ldp: presentation proof not bound to the request")
	// ErrProofPurpose: a proof's purpose is not the expected one, or its key
	// is not authorized for it by its DID document.
	ErrProofPurpose = errors.New("ldp: proof purpose not authorized")
	// ErrHolderBinding: the presentation was not signed by its holder, or a
	// credential is not about the holder.
	ErrHolderBinding = errors.New("ldp: holder binding failed")
	// ErrInvalidCredential: vc-go rejected a credential (proof, JSON schema,
	// JSON-LD).
	ErrInvalidCredential = errors.New("ldp: invalid credential")
	// ErrIssuerBinding: a credential was signed by a key of another DID than
	// its issuer.
	ErrIssuerBinding = errors.New("ldp: credential not signed by its issuer")
	// ErrUntrustedIssuer: a credential's issuer is not in
	// Config.TrustedIssuers.
	ErrUntrustedIssuer = errors.New("ldp: untrusted issuer")
	// ErrCredentialNotYetValid: a credential's validFrom (issuanceDate) is
	// in the future.
	ErrCredentialNotYetValid = errors.New("ldp: credential not yet valid")
	// ErrCredentialExpired: a credential's validUntil (expirationDate) has
	// passed.
	ErrCredentialExpired = errors.New("ldp: credential expired")
	// ErrProofTime: the presentation proof has no created, or was created
	// in the future or longer than Config.MaxProofAge ago, or a proof's
	// expires has passed.
	ErrProofTime = errors.New("ldp: proof expired or not fresh")
	// ErrConflictingClaims: two credentials give a claim different values.
	ErrConflictingClaims = errors.New("ldp: conflicting claims")
	// ErrUnsupportedDIDMethod: the holder, a credential's issuer or a proof's
	// verificationMethod is a did:web DID.
	ErrUnsupportedDIDMethod = errors.New("ldp: unsupported DID method")
	// ErrInvalidDIDJWK: the holder, a credential's issuer or a proof's
	// verificationMethod is a did:jwk DID whose method-specific identifier
	// is not a public JWK.
	ErrInvalidDIDJWK = errors.New("ldp: invalid did:jwk")
)

// didWebPrefix starts every did:web DID and DID URL; didJWKPrefix every
// did:jwk one.
const (
	didWebPrefix = "did:web:"
	didJWKPrefix = "did:jwk:"
)

// privateJWKMembers are the JWK members (RFC 7518 section 6) that carry
// private or symmetric key material. A did:jwk holds a public key, so none
// may appear. They are rejected before the JWK is decoded: kms-go decodes it
// with go-jose v3, which validates RSA private parameters at a cost cubic in
// their size (GHSA-mgcc-cww5-fp2q) and has no release that fixes it.
var privateJWKMembers = []string{"d", "p", "q", "dp", "dq", "qi", "oth", "k"}

// Proof purposes expected on a presentation and on a credential.
const (
	proofPurposeAuthentication  = "authentication"
	proofPurposeAssertionMethod = "assertionMethod"
)

// proofRelationships maps each expected proof purpose to the verification
// relationship its key must be listed under.
var proofRelationships = map[string]did.VerificationRelationship{
	proofPurposeAuthentication:  did.Authentication,
	proofPurposeAssertionMethod: did.AssertionMethod,
}

// parserNoise are the leading messages of the errors ParsePresentation joins
// in from its enveloped and CWT parsers. checkShape rules those forms out,
// so only the JSON-LD parser's error is worth reporting.
var parserNoise = []string{
	"not a verifiable presentation envelopedCredential",
	"vpData is not a valid hex string",
}

// pinnedContexts are served from contexts/ in addition to the set did-go
// embeds (VCDM 1.1/2.0, security v1/v2, Ed25519 2018/2020, JWS 2020,
// secp256k1 2019, status list 2021, ...).
var pinnedContexts = map[string]string{
	"https://www.w3.org/ns/odrl.jsonld":                                       "odrl.jsonld",
	"https://mosip.github.io/inji-config/contexts/mock-identity-context.json": "mosip-mock-identity.jsonld",
	"https://inji.github.io/inji-config/contexts/mosip-identity-context.json": "mosip-identity.jsonld",
}

//go:embed contexts/*.jsonld
var contextFiles embed.FS

// Config is fixed for the lifetime of a Verifier.
type Config struct {
	// ContextsDir holds extra pinned JSON-LD contexts: an index.json mapping
	// context URLs to file names, plus those files. did-go's embedded set and
	// the contexts in contexts/ are always loaded. Contexts are never fetched.
	ContextsDir string
	// DIDResolver resolves issuer and holder DIDs. Nil gets a registry of
	// did:key and did:jwk. did:web DIDs are rejected whatever it resolves.
	DIDResolver vdrapi.Registry
	// TrustedIssuers are the issuer IDs whose credentials are accepted. When
	// it is empty every credential is rejected with ErrUntrustedIssuer.
	TrustedIssuers []string
	// Now is the clock credential validity periods and proof times are
	// checked against. Nil gets time.Now. vc-go also checks Data Integrity
	// proof expiry against time.Now, with no skew.
	Now func() time.Time
	// ClockSkew is the tolerance on validity periods and proof times. Zero
	// gets DefaultClockSkew.
	ClockSkew time.Duration
	// MaxProofAge caps how long before Now the presentation proof may have
	// been created. Zero gets DefaultMaxProofAge.
	MaxProofAge time.Duration
	// MaxPresentationSize caps the presentation in bytes. Zero gets
	// DefaultMaxPresentationSize.
	MaxPresentationSize int
	// MaxCredentials caps the credentials in a presentation. Zero gets
	// DefaultMaxCredentials.
	MaxCredentials int
}

// PresentationResult is returned only when every check passed.
type PresentationResult struct {
	Format string // FormatLDPVC
	// Holder is the DID that signed the presentation; every credential is
	// about it.
	Holder string
	// Claims merges the credentialSubject claims of every credential. A claim
	// two credentials both give has the same value in each.
	Claims map[string]any
	// Created is the presentation proof's created.
	Created *time.Time
}

// Verifier verifies ldp_vc presentations. It is safe for concurrent use.
type Verifier struct {
	loader    jsonld.DocumentLoader
	dids      vdrapi.Registry
	proofs    *checker.ProofChecker
	integrity *dataintegrity.Verifier
	trusted   map[string]struct{}

	now            func() time.Time
	clockSkew      time.Duration
	maxProofAge    time.Duration
	maxSize        int
	maxCredentials int
}

// New builds a Verifier from cfg.
func New(cfg Config) (*Verifier, error) {
	loader, err := newDocumentLoader(cfg.ContextsDir)
	if err != nil {
		return nil, fmt.Errorf("ldp: load JSON-LD contexts: %w", err)
	}

	dids := cfg.DIDResolver
	if dids == nil {
		dids = vdr.New(vdr.WithVDR(key.New()), vdr.WithVDR(jwk.New()))
	}

	integrity, err := dataintegrity.NewVerifier(&dataintegrity.Options{DIDResolver: dids},
		eddsa2022.NewVerifierInitializer(&eddsa2022.VerifierInitializerOptions{LDDocumentLoader: loader}),
		ecdsa2019.NewVerifierInitializer(&ecdsa2019.VerifierInitializerOptions{LDDocumentLoader: loader}),
	)
	if err != nil {
		return nil, fmt.Errorf("ldp: build data integrity verifier: %w", err)
	}

	v := &Verifier{
		loader:         loader,
		dids:           dids,
		proofs:         defaults.NewDefaultProofChecker(vermethod.NewVDRResolver(dids)),
		integrity:      integrity,
		now:            cfg.Now,
		clockSkew:      cmp.Or(cfg.ClockSkew, DefaultClockSkew),
		maxProofAge:    cmp.Or(cfg.MaxProofAge, DefaultMaxProofAge),
		maxSize:        cmp.Or(cfg.MaxPresentationSize, DefaultMaxPresentationSize),
		maxCredentials: cmp.Or(cfg.MaxCredentials, DefaultMaxCredentials),
	}
	if v.now == nil {
		v.now = time.Now
	}
	v.trusted = make(map[string]struct{}, len(cfg.TrustedIssuers))
	for _, issuer := range cfg.TrustedIssuers {
		v.trusted[issuer] = struct{}{}
	}
	return v, nil
}

// VerifyPresentation verifies the presentation and every credential it
// carries. challenge and domain (the OpenID4VP nonce and client_id) must be
// the presentation proof's. ctx is not used: vc-go takes no context.
func (v *Verifier) VerifyPresentation(_ context.Context, raw []byte, challenge, domain string) (*PresentationResult, error) {
	if challenge == "" || domain == "" {
		return nil, ErrInvalidRequest
	}
	if err := v.checkShape(raw); err != nil {
		return nil, err
	}
	vp, err := verifiable.ParsePresentation(raw,
		verifiable.WithPresProofChecker(v.proofs),
		verifiable.WithPresJSONLDDocumentLoader(v.loader),
		verifiable.WithPresStrictValidation(),
		verifiable.WithPresHolderCheck(true),
		verifiable.WithPresDataIntegrityVerifier(v.integrity),
		verifiable.WithPresExpectedDataIntegrityFields(proofPurposeAuthentication, domain, challenge),
	)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidPresentation, parserCause(err))
	}
	holder, created, err := v.checkPresentationProof(vp, challenge, domain)
	if err != nil {
		return nil, err
	}

	claims := map[string]any{}
	for i, vc := range vp.Credentials() {
		if err = v.verifyCredential(i, vc, holder); err != nil {
			return nil, err
		}
		if err = mergeSubjectClaims(claims, vc.ToRawJSON()["credentialSubject"]); err != nil {
			return nil, fmt.Errorf("%w: credential %d: %w", ErrConflictingClaims, i, err)
		}
	}
	return &PresentationResult{Format: FormatLDPVC, Holder: holder, Claims: claims, Created: &created}, nil
}

// checkShape rejects, before vc-go parses anything, input that is not a
// JSON-LD presentation with a holder and one proof, carrying one or more
// embedded JSON-LD credentials with one proof each, within the limits, and
// input that names a did:web DID or a did:jwk DID that is not a public JWK
// (checkDIDs). vc-go would otherwise also
// accept JWT, SD-JWT, CWT and enveloped forms.
func (v *Verifier) checkShape(raw []byte) error {
	if len(raw) > v.maxSize {
		return fmt.Errorf("%w: larger than %d bytes", ErrMalformed, v.maxSize)
	}
	if err := checkDepth(raw); err != nil {
		return fmt.Errorf("%w: %w", ErrMalformed, err)
	}
	var vp map[string]any
	if err := json.Unmarshal(raw, &vp); err != nil {
		return fmt.Errorf("%w: not a JSON object: %w", ErrMalformed, err)
	}
	if err := checkDocument(vp, verifiable.VPType, verifiable.VPEnvelopedType); err != nil {
		return fmt.Errorf("%w: %w", ErrMalformed, err)
	}
	if holder, _ := vp["holder"].(string); holder == "" {
		return fmt.Errorf("%w: no holder", ErrMalformed)
	}
	vcs := asList(vp["verifiableCredential"])
	if len(vcs) == 0 {
		return fmt.Errorf("%w: no credentials", ErrMalformed)
	}
	if len(vcs) > v.maxCredentials {
		return fmt.Errorf("%w: more than %d credentials", ErrMalformed, v.maxCredentials)
	}
	for i, item := range vcs {
		vc, ok := item.(map[string]any)
		if !ok {
			return fmt.Errorf("%w: credential %d is not a JSON-LD object", ErrMalformed, i)
		}
		if err := checkDocument(vc, verifiable.VCType, verifiable.VCEnvelopedType); err != nil {
			return fmt.Errorf("%w: credential %d: %w", ErrMalformed, i, err)
		}
	}
	return checkDIDs(vp, vcs)
}

// checkDIDs runs checkDID on a presentation's holder and proof
// verificationMethod, and on each credential's issuer and proof
// verificationMethod. These are the DIDs verification resolves; a credential
// subject must be the holder. vp and vcs have passed the checkShape checks.
func checkDIDs(vp map[string]any, vcs []any) error {
	if err := checkDID("presentation holder", vp["holder"]); err != nil {
		return err
	}
	if err := checkDID("presentation proof verificationMethod", proofMethod(vp)); err != nil {
		return err
	}
	for i, item := range vcs {
		vc := item.(map[string]any)
		issuer := vc["issuer"]
		if obj, ok := issuer.(map[string]any); ok {
			issuer = obj["id"]
		}
		if err := checkDID(fmt.Sprintf("credential %d issuer", i), issuer); err != nil {
			return err
		}
		if err := checkDID(fmt.Sprintf("credential %d proof verificationMethod", i), proofMethod(vc)); err != nil {
			return err
		}
	}
	return nil
}

// proofMethod returns the verificationMethod of the single proof of doc.
func proofMethod(doc map[string]any) any {
	return asList(doc["proof"])[0].(map[string]any)["verificationMethod"]
}

// checkDID fails when value, named field, is a did:web DID or DID URL, or a
// did:jwk one whose JWK is not public (checkPublicJWK). The method is matched
// case-insensitively.
func checkDID(field string, value any) error {
	s, ok := value.(string)
	if !ok {
		return nil
	}
	switch lower := strings.ToLower(s); {
	case strings.HasPrefix(lower, didWebPrefix):
		return fmt.Errorf("%w: %s %s: did:web is not supported", ErrUnsupportedDIDMethod, field, s)
	case strings.HasPrefix(lower, didJWKPrefix):
		if err := checkPublicJWK(s[len(didJWKPrefix):]); err != nil {
			return fmt.Errorf("%w: %s: %w", ErrInvalidDIDJWK, field, err)
		}
	}
	return nil
}

// checkPublicJWK fails unless the method-specific identifier at the start of
// id (a did:jwk DID or DID URL without its "did:jwk:" prefix) is a
// base64url-encoded JSON object with none of privateJWKMembers. Member names
// are matched case-insensitively, as Go's JSON decoders match them to fields.
func checkPublicJWK(id string) error {
	if end := strings.IndexAny(id, "#?/"); end >= 0 {
		id = id[:end]
	}
	decoded, err := base64.RawURLEncoding.DecodeString(id)
	if err != nil {
		return errors.New("key is not base64url encoded")
	}
	var members map[string]json.RawMessage
	if err = json.Unmarshal(decoded, &members); err != nil {
		return errors.New("key is not a JSON object")
	}
	for name := range members {
		if slices.ContainsFunc(privateJWKMembers, func(m string) bool { return strings.EqualFold(m, name) }) {
			return fmt.Errorf("key has private member %q", name)
		}
	}
	return nil
}

// checkDepth fails when raw is not JSON or nests objects and arrays deeper
// than maxJSONDepth.
func checkDepth(raw []byte) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	depth := 0
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("not JSON: %w", err)
		}
		switch tok {
		case json.Delim('{'), json.Delim('['):
			if depth++; depth > maxJSONDepth {
				return fmt.Errorf("nested deeper than %d", maxJSONDepth)
			}
		case json.Delim('}'), json.Delim(']'):
			depth--
		}
	}
}

// checkDocument checks that doc has an @context, is of type typ and not
// enveloped, and carries exactly one proof.
func checkDocument(doc map[string]any, typ, enveloped string) error {
	if doc["@context"] == nil {
		return errors.New("no @context")
	}
	types := asList(doc["type"])
	if !slices.Contains(types, any(typ)) {
		return fmt.Errorf("type is not %s", typ)
	}
	if slices.Contains(types, any(enveloped)) {
		return fmt.Errorf("%s is not supported", enveloped)
	}
	proofs := asList(doc["proof"])
	if len(proofs) != 1 {
		return fmt.Errorf("%d proofs, want 1", len(proofs))
	}
	if _, ok := proofs[0].(map[string]any); !ok {
		return errors.New("proof is not an object")
	}
	return nil
}

// asList returns a JSON value that may be a single item or an array as a
// slice.
func asList(value any) []any {
	switch v := value.(type) {
	case nil:
		return nil
	case []any:
		return v
	default:
		return []any{v}
	}
}

// parserCause drops from a ParsePresentation error the errors of the parsers
// checkShape rules out.
func parserCause(err error) error {
	errs := parserErrors(err)
	kept := slices.DeleteFunc(slices.Clone(errs), func(e error) bool {
		return slices.ContainsFunc(parserNoise, func(prefix string) bool { return strings.HasPrefix(e.Error(), prefix) })
	})
	if len(kept) == 0 || len(kept) == len(errs) {
		return err
	}
	return errors.Join(kept...)
}

// parserErrors undoes the errors.Join(finalErr, err) chain ParsePresentation
// builds as it tries one parser after another.
func parserErrors(err error) []error {
	joined, ok := err.(interface{ Unwrap() []error }) //nolint:errorlint // takes this join apart
	if !ok {
		return []error{err}
	}
	errs := joined.Unwrap()
	if len(errs) != 2 {
		return errs
	}
	return append(parserErrors(errs[0]), errs[1])
}

// checkPresentationProof checks the presentation proof's challenge, domain,
// times, purpose and key, and returns the DID that signed it, which must be
// the holder's, and its created. vc-go checks challenge and domain on Data
// Integrity proofs only.
func (v *Verifier) checkPresentationProof(vp *verifiable.Presentation, challenge, domain string) (string, time.Time, error) {
	if len(vp.Proofs) != 1 {
		return "", time.Time{}, fmt.Errorf("%w: %d proofs, want 1", ErrMalformed, len(vp.Proofs))
	}
	proof := vp.Proofs[0]
	if got, _ := proof["challenge"].(string); got != challenge {
		return "", time.Time{}, fmt.Errorf("%w: challenge %q", ErrRequestBinding, got)
	}
	if !hasDomain(proof["domain"], domain) {
		return "", time.Time{}, fmt.Errorf("%w: domain %v", ErrRequestBinding, proof["domain"])
	}
	created, err := v.checkFreshness(proof)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("%w: presentation: %w", ErrProofTime, err)
	}
	signer, err := v.proofSigner(proof, proofPurposeAuthentication)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("%w: presentation: %w", ErrProofPurpose, err)
	}
	if holder := didOf(vp.Holder); holder != signer {
		return "", time.Time{}, fmt.Errorf("%w: holder %s, signed by %s", ErrHolderBinding, holder, signer)
	}
	return signer, created, nil
}

// checkFreshness checks that the presentation proof was created no later
// than now and no more than MaxProofAge before it, and has not expired, all
// within the clock skew. It returns the proof's created. The challenge
// alone would let a presentation be replayed for as long as its nonce is
// accepted.
func (v *Verifier) checkFreshness(proof verifiable.Proof) (time.Time, error) {
	now := v.now()
	created, err := proofTime(proof, "created")
	if err != nil {
		return time.Time{}, err
	}
	if created == nil {
		return time.Time{}, errors.New("no created")
	}
	if created.After(now.Add(v.clockSkew)) {
		return time.Time{}, fmt.Errorf("created %s is in the future", created)
	}
	if created.Before(now.Add(-v.maxProofAge - v.clockSkew)) {
		return time.Time{}, fmt.Errorf("created %s is older than %s", created, v.maxProofAge)
	}
	return *created, v.checkProofExpiry(proof, now)
}

// checkProofExpiry fails when the proof's expires has passed at now, beyond
// the clock skew. vc-go checks it on Data Integrity proofs against time.Now
// with no skew, and neither checks nor signs it on Linked Data proofs.
func (v *Verifier) checkProofExpiry(proof verifiable.Proof, now time.Time) error {
	expires, err := proofTime(proof, "expires")
	if err != nil {
		return err
	}
	if expires != nil && expires.Before(now.Add(-v.clockSkew)) {
		return fmt.Errorf("expired at %s", expires)
	}
	return nil
}

// hasDomain reports whether a proof domain (a string or an array of strings)
// is or contains domain.
func hasDomain(value any, domain string) bool {
	switch v := value.(type) {
	case string:
		return v == domain
	case []any:
		return slices.Contains(v, any(domain))
	}
	return false
}

// verifyCredential verifies the i-th credential of a presentation signed by
// holder.
func (v *Verifier) verifyCredential(i int, vc *verifiable.Credential, holder string) error {
	opts := []verifiable.CredentialOpt{
		verifiable.WithProofChecker(v.proofs),
		verifiable.WithJSONLDDocumentLoader(v.loader),
		verifiable.WithStrictValidation(),
		verifiable.WithDataIntegrityVerifier(v.integrity),
	}
	// ParsePresentation decodes embedded JSON-LD credentials with
	// ParseCredentialJSON, which checks neither their proof nor, as called
	// there, their structure.
	if err := vc.CheckProof(opts...); err != nil {
		return credentialError(i, ErrInvalidCredential, "%w", err)
	}
	if err := vc.ValidateCredential(opts...); err != nil {
		return credentialError(i, ErrInvalidCredential, "%w", err)
	}

	proofs := vc.Proofs()
	if len(proofs) != 1 {
		return credentialError(i, ErrMalformed, "%d proofs, want 1", len(proofs))
	}
	signer, err := v.proofSigner(proofs[0], proofPurposeAssertionMethod)
	if err != nil {
		return credentialError(i, ErrProofPurpose, "%w", err)
	}
	contents := vc.Contents()
	// vc-go ties a Linked Data proof's key to the issuer, but checks a Data
	// Integrity proof against its own verificationMethod's DID only.
	issuer := contents.Issuer.ID
	if signer != issuer {
		return credentialError(i, ErrIssuerBinding, "issuer %s, signed by %s", issuer, signer)
	}
	if _, ok := v.trusted[issuer]; !ok {
		return credentialError(i, ErrUntrustedIssuer, "%s", issuer)
	}

	now := v.now()
	if contents.Issued != nil && contents.Issued.After(now.Add(v.clockSkew)) {
		return credentialError(i, ErrCredentialNotYetValid, "valid from %s", contents.Issued.Time)
	}
	if contents.Expired != nil && contents.Expired.Before(now.Add(-v.clockSkew)) {
		return credentialError(i, ErrCredentialExpired, "valid until %s", contents.Expired.Time)
	}
	if err = v.checkProofExpiry(proofs[0], now); err != nil {
		return credentialError(i, ErrProofTime, "%w", err)
	}

	if len(contents.Subject) == 0 {
		return credentialError(i, ErrHolderBinding, "no credentialSubject")
	}
	for _, subject := range contents.Subject {
		if subject.ID != holder {
			return credentialError(i, ErrHolderBinding, "subject %q is not the holder %s", subject.ID, holder)
		}
	}
	return nil
}

// credentialError wraps kind with the index of the credential and the
// formatted detail.
func credentialError(i int, kind error, format string, args ...any) error {
	return fmt.Errorf("%w: credential %d: %w", kind, i, fmt.Errorf(format, args...))
}

// proofSigner checks that proof has purpose and that the DID its
// verificationMethod belongs to lists that key under the matching
// verification relationship, and returns that DID. vc-go checks this for
// Data Integrity proofs only; for Linked Data proofs it accepts a key under
// any relationship except keyAgreement.
func (v *Verifier) proofSigner(proof verifiable.Proof, purpose string) (string, error) {
	if got, _ := proof["proofPurpose"].(string); got != purpose {
		return "", fmt.Errorf("proofPurpose %q, want %q", got, purpose)
	}
	method, _ := proof["verificationMethod"].(string)
	signer := didOf(method)
	res, err := v.dids.Resolve(signer)
	if err != nil {
		return "", fmt.Errorf("resolve %s: %w", signer, err)
	}
	doc := res.DIDDocument
	rel := proofRelationships[purpose]
	for _, ver := range doc.VerificationMethods(rel)[rel] {
		id := ver.VerificationMethod.ID
		if strings.HasPrefix(id, "#") {
			id = doc.ID + id
		}
		if id == method {
			return signer, nil
		}
	}
	return "", fmt.Errorf("%s is not an %s key of %s", method, purpose, signer)
}

// didOf returns the DID of a DID URL.
func didOf(didURL string) string {
	id, _, _ := strings.Cut(didURL, "#")
	return id
}

// mergeSubjectClaims copies the claims of a credentialSubject (an object or
// an array of objects) into claims. It fails on a claim claims already holds
// with another value.
func mergeSubjectClaims(claims map[string]any, subject any) error {
	switch s := subject.(type) {
	case map[string]any:
		for name, value := range s {
			if prev, ok := claims[name]; ok && !reflect.DeepEqual(prev, value) {
				return fmt.Errorf("%q", name)
			}
			claims[name] = value
		}
	case []any:
		for _, item := range s {
			if err := mergeSubjectClaims(claims, item); err != nil {
				return err
			}
		}
	}
	return nil
}

// proofTime parses the time a proof gives under name. It is nil when the
// proof has none.
func proofTime(proof verifiable.Proof, name string) (*time.Time, error) {
	value, ok := proof[name]
	if !ok {
		return nil, nil
	}
	s, _ := value.(string)
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return nil, fmt.Errorf("%s %v: %w", name, value, err)
	}
	return &t, nil
}

func newDocumentLoader(dir string) (*documentloader.DocumentLoader, error) {
	contexts, err := readContexts(pinnedContexts, func(file string) ([]byte, error) {
		return contextFiles.ReadFile("contexts/" + file)
	})
	if err != nil {
		return nil, err
	}
	if dir != "" {
		raw, err := os.ReadFile(filepath.Join(dir, "index.json"))
		if err != nil {
			return nil, err
		}
		index := map[string]string{}
		if err = json.Unmarshal(raw, &index); err != nil {
			return nil, fmt.Errorf("%s: %w", filepath.Join(dir, "index.json"), err)
		}
		extra, err := readContexts(index, func(file string) ([]byte, error) {
			return os.ReadFile(filepath.Join(dir, file))
		})
		if err != nil {
			return nil, err
		}
		contexts = append(contexts, extra...)
	}

	provider := mem.NewProvider()
	contextStore, err := ldstore.NewContextStore(provider)
	if err != nil {
		return nil, err
	}
	remoteProviderStore, err := ldstore.NewRemoteProviderStore(provider)
	if err != nil {
		return nil, err
	}
	return documentloader.NewDocumentLoader(ldStores{contextStore, remoteProviderStore},
		documentloader.WithExtraContexts(contexts...))
}

// readContexts reads the context of each URL in index (URL -> file name).
func readContexts(index map[string]string, read func(file string) ([]byte, error)) ([]ldcontext.Document, error) {
	docs := make([]ldcontext.Document, 0, len(index))
	for u, file := range index {
		content, err := read(file)
		if err != nil {
			return nil, err
		}
		docs = append(docs, ldcontext.Document{URL: u, Content: content})
	}
	return docs, nil
}

// ldStores is the store provider documentloader.NewDocumentLoader takes.
type ldStores struct {
	contexts        ldstore.ContextStore
	remoteProviders ldstore.RemoteProviderStore
}

func (s ldStores) JSONLDContextStore() ldstore.ContextStore { return s.contexts }

func (s ldStores) JSONLDRemoteProviderStore() ldstore.RemoteProviderStore { return s.remoteProviders }
