/*
 * This Source Code Form is subject to the terms of the Mozilla Public
 * License, v. 2.0. If a copy of the MPL was not distributed with this
 * file, You can obtain one at https://mozilla.org/MPL/2.0/.
 */

// Package verifierclient holds the data access behind eSignet's OpenID4VP verifier client
// configuration: the verifier_client_config table (subpackage db) and the trusted issuer CA
// certificates, which are PEM files named <sha256-thumbprint>.pem in a mounted directory rather
// than database rows. The Thunder-facing VCVerifierClientConfigProvider built on top of them
// lives in internal/engine (verifier_client_config_provider.go).
package verifierclient

import (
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

// trustAnchorFileExt is the extension of every trust anchor file: <thumbprint>.pem.
const trustAnchorFileExt = ".pem"

// thumbprintPattern is the only accepted thumbprint form: the lowercase hex
// SHA-256 of the certificate's DER encoding. Validating against it before the
// thumbprint is joined into a file path also rules out path traversal.
var thumbprintPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

var (
	// errInvalidThumbprint is returned for a thumbprint that is not lowercase hex SHA-256.
	errInvalidThumbprint = errors.New("invalid trust anchor thumbprint")
	// errNoUsableTrustAnchor is returned when every referenced anchor is outside its validity period.
	errNoUsableTrustAnchor = errors.New("no referenced trust anchor is currently valid")
)

// TrustAnchorResolver resolves trust anchor thumbprints to CA certificates.
type TrustAnchorResolver interface {
	// Resolve returns the currently valid certificates for thumbprints, keyed by the base64url
	// SubjectKeyId of each certificate (the DCQL "aki" value and the key Thunder expects in
	// VCVerifierClientConfig.TrustedAuthorities).
	Resolve(ctx context.Context, thumbprints []string) (map[string]*x509.Certificate, error)
}

// trustAnchor is a loaded, verified trust anchor certificate.
type trustAnchor struct {
	cert *x509.Certificate
	ski  string
}

type cachedTrustAnchor struct {
	anchor    trustAnchor
	expiresAt time.Time
}

// TrustAnchorStore loads CA certificates from a directory of PEM files, each
// named after its SHA-256 thumbprint (<thumbprint>.pem). A file is read once
// and its parsed certificate is cached in memory for the configured TTL; the
// next lookup after expiry re-reads it, so a replaced or removed file takes
// effect within one TTL without a restart.
type TrustAnchorStore struct {
	dir    string
	ttl    time.Duration
	now    func() time.Time
	logger *applog.Logger

	mu    sync.Mutex
	cache map[string]cachedTrustAnchor
}

var _ TrustAnchorResolver = (*TrustAnchorStore)(nil)

// NewTrustAnchorStore returns a store reading trust anchors from dir and caching
// each for ttl.
func NewTrustAnchorStore(dir string, ttl time.Duration) *TrustAnchorStore {
	return &TrustAnchorStore{
		dir:    dir,
		ttl:    ttl,
		now:    time.Now,
		logger: applog.GetLogger().Named("verifierclient.trustanchor"),
		cache:  map[string]cachedTrustAnchor{},
	}
}

// Resolve implements TrustAnchorResolver. Every thumbprint must name a readable,
// well-formed CA certificate whose content matches its thumbprint; otherwise the
// whole call fails, so a misconfigured row fails closed. Anchors outside their
// validity period are skipped (so an expired CA can stay listed during rotation),
// but at least one must remain.
func (s *TrustAnchorStore) Resolve(ctx context.Context, thumbprints []string) (map[string]*x509.Certificate, error) {
	if len(thumbprints) == 0 {
		return nil, errors.New("no trust anchor thumbprints configured")
	}
	now := s.now()
	out := make(map[string]*x509.Certificate, len(thumbprints))
	owners := make(map[string]string, len(thumbprints))
	for _, tp := range thumbprints {
		anchor, err := s.get(tp, now)
		if err != nil {
			return nil, err
		}
		if now.Before(anchor.cert.NotBefore) || now.After(anchor.cert.NotAfter) {
			s.logger.Warn(ctx, "skipping trust anchor outside its validity period",
				applog.String("thumbprint", tp), applog.String("not_after", anchor.cert.NotAfter.UTC().Format(time.RFC3339)))
			continue
		}
		// Thunder keys anchors by SubjectKeyId, so two anchors sharing one would shadow each other.
		if owner, ok := owners[anchor.ski]; ok {
			return nil, fmt.Errorf("trust anchors %s and %s have the same subject key identifier", owner, tp)
		}
		owners[anchor.ski] = tp
		out[anchor.ski] = anchor.cert
	}
	if len(out) == 0 {
		return nil, errNoUsableTrustAnchor
	}
	return out, nil
}

// get returns the cached anchor for thumbprint, loading it from disk on a miss or
// after the cached copy expired. Load errors are not cached.
func (s *TrustAnchorStore) get(thumbprint string, now time.Time) (trustAnchor, error) {
	if !thumbprintPattern.MatchString(thumbprint) {
		return trustAnchor{}, fmt.Errorf("%w: %q", errInvalidThumbprint, thumbprint)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if c, ok := s.cache[thumbprint]; ok && now.Before(c.expiresAt) {
		return c.anchor, nil
	}
	anchor, err := s.load(thumbprint)
	if err != nil {
		delete(s.cache, thumbprint)
		return trustAnchor{}, err
	}
	s.cache[thumbprint] = cachedTrustAnchor{anchor: anchor, expiresAt: now.Add(s.ttl)}
	return anchor, nil
}

// load reads and verifies <dir>/<thumbprint>.pem.
func (s *TrustAnchorStore) load(thumbprint string) (trustAnchor, error) {
	path := filepath.Join(s.dir, thumbprint+trustAnchorFileExt)
	data, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return trustAnchor{}, fmt.Errorf("read trust anchor %s: %w", thumbprint, err)
	}
	block, _ := pem.Decode(data)
	if block == nil || block.Type != "CERTIFICATE" {
		return trustAnchor{}, fmt.Errorf("trust anchor %s: file is not a PEM CERTIFICATE", thumbprint)
	}
	sum := sha256.Sum256(block.Bytes)
	if hex.EncodeToString(sum[:]) != thumbprint {
		return trustAnchor{}, fmt.Errorf("trust anchor %s: certificate SHA-256 does not match the file name", thumbprint)
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return trustAnchor{}, fmt.Errorf("trust anchor %s: parse certificate: %w", thumbprint, err)
	}
	if !cert.BasicConstraintsValid || !cert.IsCA {
		return trustAnchor{}, fmt.Errorf("trust anchor %s: certificate is not a CA", thumbprint)
	}
	ski, err := subjectKeyID(cert)
	if err != nil {
		return trustAnchor{}, fmt.Errorf("trust anchor %s: subject key identifier: %w", thumbprint, err)
	}
	return trustAnchor{cert: cert, ski: ski}, nil
}

// EngineTrustedAnchors lists every trust anchor file in the directory as a Thunder
// engine trust anchor entry (name = thumbprint, absolute cert_file path), after
// verifying each one. Thunder's engine needs at least one configured anchor for
// issuer chain verification to run at all; the per-verifier TrustedAuthorities
// returned by the provider then restrict which of them a wallet may present.
// Files without the .pem extension (e.g. a README) are ignored.
func (s *TrustAnchorStore) EngineTrustedAnchors() ([]engineconfig.TrustedAnchorEntry, error) {
	absDir, err := filepath.Abs(s.dir)
	if err != nil {
		return nil, fmt.Errorf("resolve trust anchor directory %q: %w", s.dir, err)
	}
	entries, err := os.ReadDir(absDir)
	if err != nil {
		return nil, fmt.Errorf("read trust anchor directory %q: %w", absDir, err)
	}
	now := s.now()
	var out []engineconfig.TrustedAnchorEntry
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, trustAnchorFileExt) {
			continue
		}
		tp := strings.TrimSuffix(name, trustAnchorFileExt)
		if _, err := s.get(tp, now); err != nil {
			return nil, err
		}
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
