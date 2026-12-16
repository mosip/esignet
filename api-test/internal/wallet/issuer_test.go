package wallet

import (
	"crypto/x509"
	"encoding/pem"
	"os"
	"path/filepath"
	"testing"
)

func TestLoadIssuerAndChain(t *testing.T) {
	root, err := NewSelfSignedIssuer("https://issuer.example")
	if err != nil {
		t.Fatal(err)
	}
	other, err := NewSelfSignedIssuer("https://issuer.example")
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(root.key)
	if err != nil {
		t.Fatal(err)
	}
	key := string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))
	write := func(content string) string {
		p := filepath.Join(t.TempDir(), "issuer.pem")
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}

	got, err := LoadIssuer(write(key + root.CertificatePEM()))
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != "https://issuer.example" || got.KeyID() == "" || got.KeyID() != root.KeyID() {
		t.Errorf("loaded issuer %q, key id %q, want key id %q", got.ID, got.KeyID(), root.KeyID())
	}
	for name, content := range map[string]string{
		"empty": "", "no certificate": key, "no key": root.CertificatePEM(),
		"another key's certificate": key + other.CertificatePEM(),
		"two certificates":          key + root.CertificatePEM() + root.CertificatePEM(),
	} {
		if _, err := LoadIssuer(write(content)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}

	chained, err := NewChainedIssuer(got)
	if err != nil {
		t.Fatal(err)
	}
	if len(chained.chain) != 2 || chained.ID != root.ID {
		t.Fatalf("chain of %d certificates for %q, want leaf and intermediate", len(chained.chain), chained.ID)
	}
	leaf, _ := x509.ParseCertificate(chained.chain[0])
	inter, _ := x509.ParseCertificate(chained.chain[1])
	verify := func(anchor *Issuer, withIntermediate bool) error {
		roots, inters := x509.NewCertPool(), x509.NewCertPool()
		roots.AppendCertsFromPEM([]byte(anchor.CertificatePEM()))
		if withIntermediate {
			inters.AddCert(inter)
		}
		_, err := leaf.Verify(x509.VerifyOptions{Roots: roots, Intermediates: inters,
			KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageAny}})
		return err
	}
	if err := verify(got, true); err != nil {
		t.Errorf("chain to its root: %v", err)
	}
	if verify(got, false) == nil || verify(other, true) == nil {
		t.Error("leaf verified without the intermediate, or against another root")
	}
}
