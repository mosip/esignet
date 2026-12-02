package wallet

import (
	"crypto"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"math/big"
	"strings"
)

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

func b64Decode(s string) ([]byte, error) {
	return base64.RawURLEncoding.DecodeString(strings.TrimRight(s, "="))
}

// signES256 returns a compact JWS over header and claims, signed with a P-256 key. header gains
// "alg": "ES256"; the signature is the raw r||s form JWS uses (RFC 7518 §3.4).
func signES256(key *ecdsa.PrivateKey, header, claims map[string]any) (string, error) {
	header["alg"] = "ES256"
	h, err := json.Marshal(header)
	if err != nil {
		return "", err
	}
	c, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	input := b64(h) + "." + b64(c)
	sum := sha256.Sum256([]byte(input))
	r, s, err := ecdsa.Sign(rand.Reader, key, sum[:])
	if err != nil {
		return "", err
	}
	sig := make([]byte, 64)
	r.FillBytes(sig[:32])
	s.FillBytes(sig[32:])
	return input + "." + b64(sig), nil
}

// decodeJWT returns the header and claims of a compact JWS without verifying it.
func decodeJWT(token string) (header, claims map[string]any, err error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return nil, nil, fmt.Errorf("not a compact JWS: %d segments", len(parts))
	}
	for i, dst := range []*map[string]any{&header, &claims} {
		raw, err := b64Decode(parts[i])
		if err != nil {
			return nil, nil, fmt.Errorf("segment %d: %w", i, err)
		}
		if err := json.Unmarshal(raw, dst); err != nil {
			return nil, nil, fmt.Errorf("segment %d: %w", i, err)
		}
	}
	return header, claims, nil
}

// verifyJWS checks a compact JWS signature against pub, for the algorithms a verifier may sign
// its request object with.
func verifyJWS(token string, pub crypto.PublicKey) error {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return errors.New("not a compact JWS")
	}
	header, _, err := decodeJWT(token)
	if err != nil {
		return err
	}
	sig, err := b64Decode(parts[2])
	if err != nil {
		return fmt.Errorf("signature: %w", err)
	}
	input := []byte(parts[0] + "." + parts[1])
	alg, _ := header["alg"].(string)

	digest := func(h hash.Hash) []byte { h.Write(input); return h.Sum(nil) }
	switch alg {
	case "ES256", "ES384", "ES512":
		k, ok := pub.(*ecdsa.PublicKey)
		if !ok {
			return fmt.Errorf("%s needs an EC key, got %T", alg, pub)
		}
		h := map[string]hash.Hash{"ES256": sha256.New(), "ES384": sha512.New384(), "ES512": sha512.New()}[alg]
		n := len(sig) / 2
		if len(sig) == 0 || len(sig)%2 != 0 {
			return errors.New("malformed EC signature")
		}
		r, s := new(big.Int).SetBytes(sig[:n]), new(big.Int).SetBytes(sig[n:])
		if !ecdsa.Verify(k, digest(h), r, s) {
			return errors.New("EC signature does not verify")
		}
		return nil
	case "RS256", "PS256", "RS384", "PS384", "RS512", "PS512":
		k, ok := pub.(*rsa.PublicKey)
		if !ok {
			return fmt.Errorf("%s needs an RSA key, got %T", alg, pub)
		}
		hashes := map[string]crypto.Hash{"256": crypto.SHA256, "384": crypto.SHA384, "512": crypto.SHA512}
		ch := hashes[alg[2:]]
		d := digest(ch.New())
		if alg[0] == 'R' {
			return rsa.VerifyPKCS1v15(k, ch, d, sig)
		}
		return rsa.VerifyPSS(k, ch, d, sig, &rsa.PSSOptions{SaltLength: rsa.PSSSaltLengthAuto})
	case "EdDSA", "Ed25519":
		k, ok := pub.(ed25519.PublicKey)
		if !ok {
			return fmt.Errorf("%s needs an Ed25519 key, got %T", alg, pub)
		}
		if !ed25519.Verify(k, input, sig) {
			return errors.New("EdDSA signature does not verify")
		}
		return nil
	default:
		return fmt.Errorf("unsupported JWS alg %q", alg)
	}
}

// curveName returns the JWK "crv" for an EC curve.
func curveName(c elliptic.Curve) (string, int, error) {
	switch c {
	case elliptic.P256():
		return "P-256", 32, nil
	case elliptic.P384():
		return "P-384", 48, nil
	case elliptic.P521():
		return "P-521", 66, nil
	}
	return "", 0, fmt.Errorf("unsupported curve %v", c.Params().Name)
}

// ecPublicJWK encodes an EC public key as a JWK (kty, crv, x, y).
func ecPublicJWK(pub *ecdsa.PublicKey) (map[string]any, error) {
	crv, size, err := curveName(pub.Curve)
	if err != nil {
		return nil, err
	}
	k, err := pub.ECDH()
	if err != nil {
		return nil, err
	}
	raw := k.Bytes() // 0x04 || X || Y
	return map[string]any{"kty": "EC", "crv": crv, "x": b64(raw[1 : 1+size]), "y": b64(raw[1+size:])}, nil
}

// ecdhPublicJWK encodes an ECDH public key (as used for the ephemeral key of ECDH-ES) as a JWK.
func ecdhPublicJWK(pub *ecdh.PublicKey) (map[string]any, error) {
	raw := pub.Bytes()
	var crv string
	switch pub.Curve() {
	case ecdh.P256():
		crv = "P-256"
	case ecdh.P384():
		crv = "P-384"
	case ecdh.P521():
		crv = "P-521"
	default:
		return nil, errors.New("unsupported ECDH curve")
	}
	size := (len(raw) - 1) / 2
	return map[string]any{"kty": "EC", "crv": crv, "x": b64(raw[1 : 1+size]), "y": b64(raw[1+size:])}, nil
}

// ecdhKeyFromJWK decodes an EC public JWK into an ECDH key for ECDH-ES.
func ecdhKeyFromJWK(jwk map[string]any) (*ecdh.PublicKey, error) {
	if kty, _ := jwk["kty"].(string); kty != "EC" {
		return nil, fmt.Errorf("encryption key kty %q, want EC", jwk["kty"])
	}
	var curve ecdh.Curve
	var size int
	switch crv, _ := jwk["crv"].(string); crv {
	case "P-256":
		curve, size = ecdh.P256(), 32
	case "P-384":
		curve, size = ecdh.P384(), 48
	case "P-521":
		curve, size = ecdh.P521(), 66
	default:
		return nil, fmt.Errorf("unsupported encryption key crv %q", crv)
	}
	xs, _ := jwk["x"].(string)
	ys, _ := jwk["y"].(string)
	x, err := b64Decode(xs)
	if err != nil {
		return nil, fmt.Errorf("x: %w", err)
	}
	y, err := b64Decode(ys)
	if err != nil {
		return nil, fmt.Errorf("y: %w", err)
	}
	if len(x) != size || len(y) != size {
		return nil, fmt.Errorf("coordinates are %d/%d bytes, want %d", len(x), len(y), size)
	}
	return curve.NewPublicKey(append(append([]byte{4}, x...), y...))
}

// jwkThumbprint returns the RFC 7638 SHA-256 thumbprint of an EC public JWK.
func jwkThumbprint(jwk map[string]any) string {
	// Required members only, in lexicographic order, no whitespace.
	canonical := fmt.Sprintf(`{"crv":%q,"kty":%q,"x":%q,"y":%q}`, jwk["crv"], jwk["kty"], jwk["x"], jwk["y"])
	sum := sha256.Sum256([]byte(canonical))
	return b64(sum[:])
}
