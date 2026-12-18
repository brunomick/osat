package tlssession

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"math/big"
	"testing"
	"time"
)

// Tests for the osat changes (see OSAT.md).

func osatCert(t *testing.T, cn string, ca bool, parent *x509.Certificate, parentKey *ecdsa.PrivateKey) (*x509.Certificate, *ecdsa.PrivateKey) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(time.Now().UnixNano()),
		Subject:               pkix.Name{CommonName: cn},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		BasicConstraintsValid: true,
		IsCA:                  ca,
	}
	if ca {
		tmpl.KeyUsage = x509.KeyUsageCertSign
	} else {
		tmpl.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}
	}
	if parent == nil {
		parent, parentKey = tmpl, key
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, parent, &key.PublicKey, parentKey)
	if err != nil {
		t.Fatal(err)
	}
	c, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	return c, key
}

// The server may send its certificate with an intermediate CA, and VerifyServerCert gets the last
// word on the server's certificate.
func TestOsatCustomVerify(t *testing.T) {
	root, rootKey := osatCert(t, "root", true, nil, nil)
	inter, interKey := osatCert(t, "intermediate", true, root, rootKey)
	leaf, _ := osatCert(t, "server", false, inter, interKey)
	pool := x509.NewCertPool()
	pool.AddCert(root)

	var seen []byte
	cfg := &certConfig{ca: pool, verify: func(der []byte) error { seen = der; return nil }}
	verify := customVerifyFactory(cfg)
	if err := verify([][]byte{leaf.Raw, inter.Raw}, nil); err != nil {
		t.Fatalf("chain with intermediate: %v", err)
	}
	if string(seen) != string(leaf.Raw) {
		t.Fatal("VerifyServerCert did not get the leaf")
	}
	if err := verify([][]byte{leaf.Raw}, nil); !errors.Is(err, ErrCannotVerifyCertChain) {
		t.Fatalf("without the intermediate: err = %v", err)
	}
	// the intermediate completes the chain but is no trust anchor
	other, otherKey := osatCert(t, "other root", true, nil, nil)
	stranger, _ := osatCert(t, "server", false, other, otherKey)
	if err := verify([][]byte{stranger.Raw, other.Raw}, nil); !errors.Is(err, ErrCannotVerifyCertChain) {
		t.Fatalf("chain to another root: err = %v", err)
	}
	cfg.verify = func([]byte) error { return errors.New("wrong name") }
	if err := verify([][]byte{leaf.Raw, inter.Raw}, nil); !errors.Is(err, ErrCannotVerifyCertChain) {
		t.Fatalf("VerifyServerCert error: err = %v", err)
	}
}
