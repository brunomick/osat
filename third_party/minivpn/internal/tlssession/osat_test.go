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

	"github.com/ooni/minivpn/internal/model"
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

// A TLS record bigger than a control packet (a client certificate chain) goes in several packets
// of at most maxControlPayload bytes, in order; the caller's buffer is not kept.
func TestOsatTLSBioSplitsRecords(t *testing.T) {
	down := make(chan []byte, 10)
	bio := newTLSBio(model.NewTestLogger(), make(chan []byte), down)
	record := make([]byte, 2*maxControlPayload+300)
	for i := range record {
		record[i] = byte(i)
	}
	n, err := bio.Write(record)
	if err != nil || n != len(record) {
		t.Fatalf("Write = %d, %v", n, err)
	}
	close(down)
	var got []byte
	for chunk := range down {
		if len(chunk) > maxControlPayload {
			t.Fatalf("chunk of %d bytes", len(chunk))
		}
		got = append(got, chunk...)
	}
	for i := range record {
		record[i] = 0 // the caller reuses its buffer
	}
	if len(got) != 2*maxControlPayload+300 || got[1] != 1 || got[len(got)-1] != byte(len(got)-1) {
		t.Fatalf("got %d bytes back", len(got))
	}
}
