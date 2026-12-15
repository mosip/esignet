package wallet

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"net/url"
	"sort"
	"strings"
	"time"
)

// Issuer signs SD-JWT VCs (format dc+sd-jwt). Its certificate chain goes in the issuer JWT's x5c
// header, which is how eSignet's verifier finds the issuer key. A verifier that enforces trusted
// issuers must have the chain's root among its trust anchors; one that does not accepts any chain.
type Issuer struct {
	// ID is the credential's "iss" claim.
	ID    string
	key   *ecdsa.PrivateKey
	chain [][]byte // DER, leaf first
}

// NewIssuer returns an issuer that signs with key (P-256) and presents chain (DER, leaf first).
func NewIssuer(id string, key *ecdsa.PrivateKey, chain [][]byte) (*Issuer, error) {
	if key == nil || key.Curve != elliptic.P256() {
		return nil, errors.New("issuer key must be P-256 (ES256)")
	}
	if len(chain) == 0 {
		return nil, errors.New("issuer needs a certificate chain for x5c")
	}
	return &Issuer{ID: id, key: key, chain: chain}, nil
}

// NewSelfSignedIssuer returns an issuer with a fresh P-256 key and a self-signed certificate.
// It passes eSignet's verifier only when trusted-issuer checks are off, or when the certificate
// (see CertificatePEM) has been added to the deployment's trust anchors.
func NewSelfSignedIssuer(id string) (*Issuer, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 62))
	if err != nil {
		return nil, err
	}
	tmpl := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: "eSignet api-test wallet issuer", Organization: []string{"api-test"}},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(365 * 24 * time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		BasicConstraintsValid: true,
		IsCA:                  true,
	}
	if u, err := url.Parse(id); err == nil && u.Scheme != "" && u.Host != "" {
		tmpl.URIs = []*url.URL{u}
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		return nil, err
	}
	return NewIssuer(id, key, [][]byte{der})
}

// CertificatePEM returns the issuer's chain as PEM, for adding to a verifier's trust anchors.
func (i *Issuer) CertificatePEM() string {
	var sb strings.Builder
	for _, der := range i.chain {
		_ = pem.Encode(&sb, &pem.Block{Type: "CERTIFICATE", Bytes: der})
	}
	return sb.String()
}

// x5c returns the chain in the x5c header form (standard base64 DER, not base64url).
func (i *Issuer) x5c() []string {
	out := make([]string, len(i.chain))
	for n, der := range i.chain {
		out[n] = base64.StdEncoding.EncodeToString(der)
	}
	return out
}

// disclosure is one SD-JWT disclosure: base64url(JSON [salt, name, value]) and its digest.
type disclosure struct {
	raw    string
	digest string
	path   string // dotted claim path it discloses
}

func newDisclosure(path, name string, value any) (disclosure, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return disclosure{}, err
	}
	j, err := json.Marshal([]any{b64(salt), name, value})
	if err != nil {
		return disclosure{}, err
	}
	raw := b64(j)
	sum := sha256.Sum256([]byte(raw))
	return disclosure{raw: raw, digest: b64(sum[:]), path: path}, nil
}

// credential is an issued SD-JWT VC: the issuer-signed JWT plus every disclosure, keyed by path.
type credential struct {
	issuerJWT   string
	disclosures map[string]disclosure
}

// issue signs an SD-JWT VC of type vct over claims, bound to holder (cnf.jwk). Every leaf claim
// (dotted path through nested objects) is made selectively disclosable, so a presentation can
// reveal exactly the claims a request asks for. now sets iat; the credential is valid for a year.
func (i *Issuer) issue(vct string, claims map[string]any, holder *ecdsa.PublicKey, now time.Time) (*credential, error) {
	cnf, err := ecPublicJWK(holder)
	if err != nil {
		return nil, err
	}
	payload, ds, err := sdObject(claims, "")
	if err != nil {
		return nil, err
	}
	payload["iss"] = i.ID
	payload["iat"] = now.Unix()
	payload["exp"] = now.Add(365 * 24 * time.Hour).Unix()
	payload["vct"] = vct
	payload["cnf"] = map[string]any{"jwk": cnf}
	payload["_sd_alg"] = "sha-256"

	jwt, err := signES256(i.key, map[string]any{"typ": "dc+sd-jwt", "x5c": i.x5c()}, payload)
	if err != nil {
		return nil, err
	}
	byPath := make(map[string]disclosure, len(ds))
	for _, d := range ds {
		byPath[d.path] = d
	}
	return &credential{issuerJWT: jwt, disclosures: byPath}, nil
}

// sdObject turns obj into an SD-JWT payload object: every member becomes a disclosure whose digest
// is listed in "_sd". A nested object is itself made selectively disclosable after its own members
// are, so revealing a nested claim needs its enclosing disclosures too.
func sdObject(obj map[string]any, prefix string) (map[string]any, []disclosure, error) {
	out := map[string]any{}
	var all []disclosure
	var digests []string
	for name, value := range obj {
		path := name
		if prefix != "" {
			path = prefix + "." + name
		}
		if nested, ok := value.(map[string]any); ok {
			inner, ds, err := sdObject(nested, path)
			if err != nil {
				return nil, nil, err
			}
			all = append(all, ds...)
			value = inner
		}
		d, err := newDisclosure(path, name, value)
		if err != nil {
			return nil, nil, err
		}
		all = append(all, d)
		digests = append(digests, d.digest)
	}
	// Sorted, so digest order does not reveal claim order.
	sort.Strings(digests)
	if len(digests) > 0 {
		out["_sd"] = digests
	}
	return out, all, nil
}

// disclosuresFor returns the disclosures that reveal the claim at path: the claim's own and those
// of every enclosing object, outermost first.
func (c *credential) disclosuresFor(path string) ([]disclosure, error) {
	segs := strings.Split(path, ".")
	var out []disclosure
	for n := range segs {
		p := strings.Join(segs[:n+1], ".")
		d, ok := c.disclosures[p]
		if !ok {
			return nil, fmt.Errorf("credential has no claim %q", p)
		}
		out = append(out, d)
	}
	return out, nil
}

// keyBinding is what the holder signs over a presentation (the KB-JWT claims).
type keyBinding struct {
	audience string
	nonce    string
	iat      time.Time
}

// present returns the compact SD-JWT presentation issuerJWT~d1~...~dn~kb-jwt revealing ds. A nil
// kb leaves the key-binding JWT off (the presentation then ends with "~").
func (c *credential) present(ds []disclosure, holder *ecdsa.PrivateKey, kb *keyBinding) (string, error) {
	var sb strings.Builder
	sb.WriteString(c.issuerJWT)
	sb.WriteString("~")
	for _, d := range ds {
		sb.WriteString(d.raw)
		sb.WriteString("~")
	}
	sdInput := sb.String()
	if kb == nil {
		return sdInput, nil
	}
	sum := sha256.Sum256([]byte(sdInput))
	kbJWT, err := signES256(holder, map[string]any{"typ": "kb+jwt"}, map[string]any{
		"iat":     kb.iat.Unix(),
		"aud":     kb.audience,
		"nonce":   kb.nonce,
		"sd_hash": b64(sum[:]),
	})
	if err != nil {
		return "", err
	}
	return sdInput + kbJWT, nil
}
