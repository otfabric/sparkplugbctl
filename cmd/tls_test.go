// SPDX-License-Identifier: MIT

package cmd

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"io"
	"log/slog"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	mochi "github.com/mochi-mqtt/server/v2"
	"github.com/mochi-mqtt/server/v2/hooks/auth"
	"github.com/mochi-mqtt/server/v2/listeners"
)

// startTLSBroker serves TLS with a certificate from a private CA and returns
// the broker URL and the path of the CA certificate.
func startTLSBroker(t *testing.T) (string, string) {
	b := startTLSBrokers(t)
	return "tls://" + b.tcpAddr, b.ca
}

// tlsBrokers is a broker that serves MQTT over TLS on tcpAddr and over
// WebSocket with TLS on wsAddr, with a certificate from the private CA in
// the file ca, and a client certificate and key of that CA in cert and key.
type tlsBrokers struct {
	tcpAddr, wsAddr string
	ca, cert, key   string
}

func startTLSBrokers(t *testing.T) tlsBrokers {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	ca := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "sparkplugbctl-test-ca"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		IsCA:                  true,
		BasicConstraintsValid: true,
		KeyUsage:              x509.KeyUsageCertSign,
	}
	caDER, err := x509.CreateCertificate(rand.Reader, ca, ca, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	leaf := &x509.Certificate{
		SerialNumber: big.NewInt(2),
		Subject:      pkix.Name{CommonName: "127.0.0.1"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		IPAddresses:  []net.IP{net.IPv4(127, 0, 0, 1)},
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	leafDER, err := x509.CreateCertificate(rand.Reader, leaf, ca, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	client := &x509.Certificate{
		SerialNumber: big.NewInt(3),
		Subject:      pkix.Name{CommonName: "sparkplugbctl-test-client"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
	}
	clientDER, err := x509.CreateCertificate(rand.Reader, client, ca, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	write := func(name, typ string, der []byte) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, pem.EncodeToMemory(&pem.Block{Type: typ, Bytes: der}), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	b := tlsBrokers{
		ca:   write("ca.pem", "CERTIFICATE", caDER),
		cert: write("client.pem", "CERTIFICATE", clientDER),
		key:  write("client.key", "EC PRIVATE KEY", keyDER),
	}
	freeAddr := func() string {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = ln.Close() }()
		return ln.Addr().String()
	}
	b.tcpAddr, b.wsAddr = freeAddr(), freeAddr()

	srv := mochi.New(&mochi.Options{Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
	if err := srv.AddHook(new(auth.AllowHook), nil); err != nil {
		t.Fatal(err)
	}
	tlsCfg := &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{leafDER}, PrivateKey: key}}}
	if err := srv.AddListener(listeners.NewTCP(listeners.Config{ID: "tls", Address: b.tcpAddr, TLSConfig: tlsCfg})); err != nil {
		t.Fatal(err)
	}
	if err := srv.AddListener(listeners.NewWebsocket(listeners.Config{ID: "wss", Address: b.wsAddr, TLSConfig: tlsCfg})); err != nil {
		t.Fatal(err)
	}
	if err := srv.Serve(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { closeBroker(srv) })
	return b
}

// Regression: --tls-ca was ignored without a client certificate, so a broker
// with a private CA could not be verified.
func TestTLSCAOnly(t *testing.T) {
	url, ca := startTLSBroker(t)
	args := []string{"publish", "--broker", url, "--topic", "spBv1.0/g/NDATA/n", "--metric", "a:Int32=1"}

	if _, _, err := run(t, nil, args...); err == nil {
		t.Fatal("connected to a private CA without --tls-ca")
	}
	stdout, _, err := run(t, nil, append(args, "--tls-ca", ca)...)
	if err != nil {
		t.Fatalf("with --tls-ca: %v", err)
	}
	if !strings.Contains(stdout, "Published 1 metric(s)") {
		t.Errorf("stdout = %q", stdout)
	}
}
