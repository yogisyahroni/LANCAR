package mtls

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

type authority struct {
	cert *x509.Certificate
	key  *ecdsa.PrivateKey
}

func newCA(t *testing.T, cn string) *authority {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("ca key: %v", err)
	}
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: cn},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(24 * time.Hour),
		IsCA:                  true,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature,
		BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatalf("ca cert: %v", err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatalf("parse ca: %v", err)
	}
	return &authority{cert: cert, key: key}
}

func (a *authority) issue(t *testing.T, cn string, dns []string, ips []net.IP, eku []x509.ExtKeyUsage) (certPEM, keyPEM []byte) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("leaf key: %v", err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(time.Now().UnixNano()),
		Subject:      pkix.Name{CommonName: cn},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  eku,
		DNSNames:     dns,
		IPAddresses:  ips,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, a.cert, &key.PublicKey, a.key)
	if err != nil {
		t.Fatalf("leaf cert: %v", err)
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatalf("marshal key: %v", err)
	}
	certPEM = pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyPEM = pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})
	return certPEM, keyPEM
}

func writeFile(t *testing.T, dir, name string, data []byte) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
	return path
}

func pair(t *testing.T, certPEM, keyPEM []byte) tls.Certificate {
	t.Helper()
	cert, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		t.Fatalf("keypair: %v", err)
	}
	return cert
}

func TestServerConfigRequiresClientCertFromSameCA(t *testing.T) {
	dir := t.TempDir()
	ca := newCA(t, "test-ca")
	rogue := newCA(t, "rogue-ca")

	serverCert, serverKey := ca.issue(t, "server", []string{"localhost"}, []net.IP{net.ParseIP("127.0.0.1")}, []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth})
	clientCert, clientKey := ca.issue(t, "client", nil, nil, []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth})
	rogueCert, rogueKey := rogue.issue(t, "rogue", nil, nil, []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth})

	caPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: ca.cert.Raw})
	cfg, err := ServerConfig(
		writeFile(t, dir, "server.crt", serverCert),
		writeFile(t, dir, "server.key", serverKey),
		writeFile(t, dir, "ca.crt", caPEM),
	)
	if err != nil {
		t.Fatalf("ServerConfig: %v", err)
	}
	if cfg.ClientAuth != tls.RequireAndVerifyClientCert {
		t.Fatalf("ClientAuth = %v, want RequireAndVerifyClientCert", cfg.ClientAuth)
	}

	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, r.TLS.PeerCertificates[0].Subject.CommonName)
	}))
	srv.TLS = cfg
	srv.StartTLS()
	defer srv.Close()

	roots := x509.NewCertPool()
	roots.AddCert(ca.cert)

	get := func(certs []tls.Certificate) (*http.Response, error) {
		return (&http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{
			RootCAs:      roots,
			Certificates: certs,
		}}}).Get(srv.URL)
	}

	resp, err := get([]tls.Certificate{pair(t, clientCert, clientKey)})
	if err != nil {
		t.Fatalf("handshake with valid client cert: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || string(body) != "client" {
		t.Fatalf("got %d %q, want 200 client", resp.StatusCode, body)
	}

	if resp, err = get(nil); err == nil {
		resp.Body.Close()
		t.Fatal("handshake without a client cert succeeded, want failure")
	}

	// GetClientCertificate forces the rogue cert onto the wire; with Certificates
	// alone Go's client silently skips a cert the server did not ask for.
	roguePair := pair(t, rogueCert, rogueKey)
	rogueClient := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{
		RootCAs: roots,
		GetClientCertificate: func(*tls.CertificateRequestInfo) (*tls.Certificate, error) {
			return &roguePair, nil
		},
	}}}
	if resp, err = rogueClient.Get(srv.URL); err == nil {
		resp.Body.Close()
		t.Fatal("handshake with a cert from a different CA succeeded, want failure")
	} else {
		t.Logf("rogue CA rejected: %v", err)
	}
}

func TestNotAfterReadsLeafExpiry(t *testing.T) {
	dir := t.TempDir()
	ca := newCA(t, "test-ca")
	certPEM, _ := ca.issue(t, "server", nil, nil, []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth})
	path := writeFile(t, dir, "server.crt", certPEM)

	got, err := NotAfter(path)
	if err != nil {
		t.Fatalf("NotAfter: %v", err)
	}
	if got.Sub(time.Now()) < 23*time.Hour {
		t.Fatalf("NotAfter = %v, want about 24h from now", got)
	}
}
