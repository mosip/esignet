/*
 * This Source Code Form is subject to the terms of the Mozilla Public
 * License, v. 2.0. If a copy of the MPL was not distributed with this
 * file, You can obtain one at https://mozilla.org/MPL/2.0/.
 */

// Package verifierclientconfig holds the data access behind eSignet's OpenID4VP verifier client
// configuration: the verifier_client_config table (subpackage db) and the trusted issuer CA
// certificates, which are PEM files named <sha256-thumbprint>.pem in a mounted directory rather
// than database rows. The Thunder-facing VCVerifierClientConfigProvider built on top of them
// lives in internal/engine (verifier_client_config_provider.go).
package verifierclientconfig

import (
	"bytes"
	"context"
	"crypto/sha1" //nolint:gosec // RFC 5280 key identifier method, not a security hash.
	"crypto/sha256"
	"crypto/x509"
	"encoding/asn1"
	"encoding/base64"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	engineconfig "github.com/thunder-id/thunderid/pkg/thunderidengine/config"

	applog "github.com/mosip/esignet/internal/log"
)

// trustedIssuerFileExt is the extension of every trusted issuer CA file: <thumbprint>.pem.
const trustedIssuerFileExt = ".pem"

// thumbprintPattern is the only accepted thumbprint form: the lowercase hex
// SHA-256 of the certificate's DER encoding. Validating against it before the
// thumbprint is joined into a file path also rules out path traversal.
var thumbprintPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

var (
	// errInvalidThumbprint is returned for a thumbprint that is not lowercase hex SHA-256.
	errInvalidThumbprint = errors.New("invalid trusted issuer thumbprint")
	// errNoUsableTrustedIssuer is returned when every referenced CA is outside its validity period.
	errNoUsableTrustedIssuer = errors.New("no referenced trusted issuer CA is currently valid")
)

// TrustedIssuerResolver resolves trusted issuer thumbprints to CA certificates.
type TrustedIssuerResolver interface {
	// Resolve returns the currently valid certificates for thumbprints, keyed by the base64url
	// SubjectKeyId of each certificate (the DCQL "aki" value and the key Thunder expects in
	// VCVerifierClientConfig.TrustedAuthorities).
	Resolve(ctx context.Context, thumbprints []string) (map[string]*x509.Certificate, error)
}

// trustedIssuerCA is a loaded, verified trusted issuer CA certificate.
type trustedIssuerCA struct {
	cert *x509.Certificate
	ski  string
}

type cachedTrustedIssuerCA struct {
	ca        trustedIssuerCA
	expiresAt time.Time
}

// trustedIssuerStore loads CA certificates from a directory of PEM files, each
// named after its SHA-256 thumbprint (<thumbprint>.pem). A file is read once
// and its parsed certificate is cached in memory for the configured TTL; the
// next lookup after expiry re-reads it, so a replaced or removed file takes
// effect within one TTL without a restart.
type trustedIssuerStore struct {
	dir    string
	ttl    time.Duration
	now    func() time.Time
	logger *applog.Logger

	mu    sync.Mutex
	cache map[string]cachedTrustedIssuerCA
}

var _ TrustedIssuerResolver = (*trustedIssuerStore)(nil)

// InitializeTrustedIssuerStore creates the private trusted-issuer store and validates every PEM
// file that will also be passed to Thunder as an engine trust anchor. The returned resolver remains
// usable when the directory does not exist, allowing the provider to start for configurations that
// do not enforce trusted issuers; resolving a configured thumbprint still fails closed.
func InitializeTrustedIssuerStore(dir string, ttl time.Duration) (
	TrustedIssuerResolver, []engineconfig.TrustedAnchorEntry, error,
) {
	store := newTrustedIssuerStore(dir, ttl)
	anchors, err := store.initialize()
	return store, anchors, err
}

func newTrustedIssuerStore(dir string, ttl time.Duration) *trustedIssuerStore {
	return &trustedIssuerStore{
		dir:    dir,
		ttl:    ttl,
		now:    time.Now,
		logger: applog.GetLogger().Named("verifierclientconfig.trustedissuer"),
		cache:  map[string]cachedTrustedIssuerCA{},
	}
}

// Resolve implements TrustedIssuerResolver. Every thumbprint must name a readable,
// well-formed CA certificate whose content matches its thumbprint; otherwise the
// whole call fails, so a misconfigured row fails closed. CAs outside their
// validity period are skipped (so an expired CA can stay listed during rotation),
// but at least one must remain.
func (s *trustedIssuerStore) Resolve(ctx context.Context, thumbprints []string) (map[string]*x509.Certificate, error) {
	if len(thumbprints) == 0 {
		return nil, errors.New("no trusted issuer thumbprints configured")
	}
	now := s.now()
	out := make(map[string]*x509.Certificate, len(thumbprints))
	owners := make(map[string]string, len(thumbprints))
	for _, tp := range thumbprints {
		ca, err := s.get(tp, now)
		if err != nil {
			return nil, err
		}
		if now.Before(ca.cert.NotBefore) || now.After(ca.cert.NotAfter) {
			s.logger.Warn(ctx, "skipping trusted issuer CA outside its validity period",
				applog.String("thumbprint", tp),
				applog.String("not_after", ca.cert.NotAfter.UTC().Format(time.RFC3339)))
			continue
		}
		// Thunder keys CAs by SubjectKeyId, so two CAs sharing one would shadow each other.
		if owner, ok := owners[ca.ski]; ok {
			return nil, fmt.Errorf("trusted issuer CAs %s and %s have the same subject key identifier", owner, tp)
		}
		owners[ca.ski] = tp
		out[ca.ski] = ca.cert
	}
	if len(out) == 0 {
		return nil, errNoUsableTrustedIssuer
	}
	return out, nil
}

// get returns the cached CA for thumbprint, loading it from disk on a miss or
// after the cached copy expired. Load errors are not cached.
func (s *trustedIssuerStore) get(thumbprint string, now time.Time) (trustedIssuerCA, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if c, ok := s.cache[thumbprint]; ok && now.Before(c.expiresAt) {
		return c.ca, nil
	}
	ca, err := loadTrustedIssuerCA(s.dir, thumbprint)
	if err != nil {
		delete(s.cache, thumbprint)
		return trustedIssuerCA{}, err
	}
	s.cache[thumbprint] = cachedTrustedIssuerCA{ca: ca, expiresAt: now.Add(s.ttl)}
	return ca, nil
}

// loadTrustedIssuerCA reads and verifies <dir>/<thumbprint>.pem.
func loadTrustedIssuerCA(dir, thumbprint string) (trustedIssuerCA, error) {
	if !thumbprintPattern.MatchString(thumbprint) {
		return trustedIssuerCA{}, fmt.Errorf("%w: %q", errInvalidThumbprint, thumbprint)
	}
	path := filepath.Join(dir, thumbprint+trustedIssuerFileExt)
	data, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return trustedIssuerCA{}, fmt.Errorf("read trusted issuer CA %s: %w", thumbprint, err)
	}
	block, rest := pem.Decode(data)
	if block == nil || block.Type != "CERTIFICATE" {
		return trustedIssuerCA{}, fmt.Errorf("trusted issuer CA %s: file is not a PEM CERTIFICATE", thumbprint)
	}
	if len(bytes.TrimSpace(rest)) != 0 {
		return trustedIssuerCA{}, fmt.Errorf(
			"trusted issuer CA %s: file must contain exactly one PEM CERTIFICATE", thumbprint)
	}
	sum := sha256.Sum256(block.Bytes)
	if hex.EncodeToString(sum[:]) != thumbprint {
		return trustedIssuerCA{}, fmt.Errorf(
			"trusted issuer CA %s: certificate SHA-256 does not match the file name", thumbprint)
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return trustedIssuerCA{}, fmt.Errorf("trusted issuer CA %s: parse certificate: %w", thumbprint, err)
	}
	if !cert.BasicConstraintsValid || !cert.IsCA {
		return trustedIssuerCA{}, fmt.Errorf("trusted issuer CA %s: certificate is not a CA", thumbprint)
	}
	ski, err := subjectKeyID(cert)
	if err != nil {
		return trustedIssuerCA{}, fmt.Errorf("trusted issuer CA %s: subject key identifier: %w", thumbprint, err)
	}
	return trustedIssuerCA{cert: cert, ski: ski}, nil
}

// initialize lists and validates the engine anchors and primes the same private store used by the
// provider. Thunder uses the global anchors to verify issuers, and the per-verifier
// TrustedAuthorities restrict which anchors a wallet may present. Non-PEM files and subdirectories
// are ignored.
func (s *trustedIssuerStore) initialize() ([]engineconfig.TrustedAnchorEntry, error) {
	absDir, err := filepath.Abs(s.dir)
	if err != nil {
		return nil, fmt.Errorf("resolve trusted issuers directory %q: %w", s.dir, err)
	}
	s.dir = absDir
	entries, err := os.ReadDir(absDir)
	if err != nil {
		return nil, fmt.Errorf("read trusted issuers directory %q: %w", absDir, err)
	}
	var out []engineconfig.TrustedAnchorEntry
	owners := make(map[string]string, len(entries))
	now := s.now()
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, trustedIssuerFileExt) {
			continue
		}
		tp := strings.TrimSuffix(name, trustedIssuerFileExt)
		ca, err := loadTrustedIssuerCA(absDir, tp)
		if err != nil {
			return nil, err
		}
		if owner, ok := owners[ca.ski]; ok {
			return nil, fmt.Errorf("trusted issuer CAs %s and %s have the same subject key identifier", owner, tp)
		}
		owners[ca.ski] = tp
		s.cache[tp] = cachedTrustedIssuerCA{ca: ca, expiresAt: now.Add(s.ttl)}
		out = append(out, engineconfig.TrustedAnchorEntry{Name: tp, CertFile: filepath.Join(absDir, name)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// subjectKeyID returns the base64url (unpadded) SubjectKeyId of cert, falling back
// to the RFC 5280 method 1 key identifier when the extension is absent. It matches
// Thunder's trust store so the DCQL aki values line up with the engine's keys.
func subjectKeyID(cert *x509.Certificate) (string, error) {
	if len(cert.SubjectKeyId) > 0 {
		return base64.RawURLEncoding.EncodeToString(cert.SubjectKeyId), nil
	}
	var spki struct {
		Algorithm asn1.RawValue
		PublicKey asn1.BitString
	}
	if _, err := asn1.Unmarshal(cert.RawSubjectPublicKeyInfo, &spki); err != nil {
		return "", err
	}
	sum := sha1.Sum(spki.PublicKey.Bytes) //nolint:gosec // RFC 5280 key identifier method.
	return base64.RawURLEncoding.EncodeToString(sum[:]), nil
}
