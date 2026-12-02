package wallet

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// gcmKeyLen returns the content-encryption key length for the AES-GCM "enc" values.
func gcmKeyLen(enc string) (int, error) {
	switch enc {
	case "A128GCM":
		return 16, nil
	case "A192GCM":
		return 24, nil
	case "A256GCM":
		return 32, nil
	}
	return 0, fmt.Errorf("unsupported JWE enc %q (AES-GCM only)", enc)
}

// encryptECDHES returns plaintext as a compact JWE for recipient: alg ECDH-ES (direct key
// agreement, RFC 7518 §4.6) with an AES-GCM enc. This is how a wallet encrypts a direct_post.jwt
// authorization response to the key in the request object's client_metadata.
func encryptECDHES(recipient *ecdh.PublicKey, kid, enc string, plaintext []byte) (string, error) {
	keyLen, err := gcmKeyLen(enc)
	if err != nil {
		return "", err
	}
	eph, err := recipient.Curve().GenerateKey(rand.Reader)
	if err != nil {
		return "", err
	}
	z, err := eph.ECDH(recipient)
	if err != nil {
		return "", err
	}
	epk, err := ecdhPublicJWK(eph.PublicKey())
	if err != nil {
		return "", err
	}
	header := map[string]any{"alg": "ECDH-ES", "enc": enc, "epk": epk}
	if kid != "" {
		header["kid"] = kid
	}
	hj, err := json.Marshal(header)
	if err != nil {
		return "", err
	}
	protected := b64(hj)

	block, err := aes.NewCipher(concatKDF(z, enc, keyLen, nil, nil))
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	iv := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(iv); err != nil {
		return "", err
	}
	sealed := gcm.Seal(nil, iv, plaintext, []byte(protected))
	ct, tag := sealed[:len(sealed)-gcm.Overhead()], sealed[len(sealed)-gcm.Overhead():]
	// ECDH-ES (direct) has no encrypted key, so the second segment is empty.
	return protected + ".." + b64(iv) + "." + b64(ct) + "." + b64(tag), nil
}

// decryptECDHES reverses encryptECDHES with the recipient's private key. The wallet never needs
// it; it lets tests (and a fake verifier) check what the wallet sent.
func decryptECDHES(priv *ecdh.PrivateKey, token string) ([]byte, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 5 {
		return nil, fmt.Errorf("not a compact JWE: %d segments", len(parts))
	}
	hj, err := b64Decode(parts[0])
	if err != nil {
		return nil, err
	}
	var header map[string]any
	if err := json.Unmarshal(hj, &header); err != nil {
		return nil, err
	}
	if header["alg"] != "ECDH-ES" {
		return nil, fmt.Errorf("alg %v, want ECDH-ES", header["alg"])
	}
	enc, _ := header["enc"].(string)
	keyLen, err := gcmKeyLen(enc)
	if err != nil {
		return nil, err
	}
	epkJWK, _ := header["epk"].(map[string]any)
	epk, err := ecdhKeyFromJWK(epkJWK)
	if err != nil {
		return nil, fmt.Errorf("epk: %w", err)
	}
	z, err := priv.ECDH(epk)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(concatKDF(z, enc, keyLen, nil, nil))
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	iv, err := b64Decode(parts[2])
	if err != nil {
		return nil, err
	}
	ct, err := b64Decode(parts[3])
	if err != nil {
		return nil, err
	}
	tag, err := b64Decode(parts[4])
	if err != nil {
		return nil, err
	}
	if len(iv) != gcm.NonceSize() {
		return nil, errors.New("bad IV length")
	}
	return gcm.Open(nil, iv, append(ct, tag...), []byte(parts[0]))
}

// concatKDF is the single-step KDF of NIST SP 800-56A as profiled by RFC 7518 §4.6.2: for direct
// ECDH-ES the AlgorithmID is the "enc" value and keyLen is that algorithm's key size.
func concatKDF(z []byte, algID string, keyLen int, apu, apv []byte) []byte {
	lp := func(b []byte) []byte {
		out := binary.BigEndian.AppendUint32(nil, uint32(len(b))) //nolint:gosec // short inputs
		return append(out, b...)
	}
	other := lp([]byte(algID))
	other = append(other, lp(apu)...)
	other = append(other, lp(apv)...)
	other = binary.BigEndian.AppendUint32(other, uint32(keyLen*8)) //nolint:gosec // 128..256

	var key []byte
	for counter := uint32(1); len(key) < keyLen; counter++ {
		h := sha256.New()
		h.Write(binary.BigEndian.AppendUint32(nil, counter))
		h.Write(z)
		h.Write(other)
		key = h.Sum(key)
	}
	return key[:keyLen]
}
