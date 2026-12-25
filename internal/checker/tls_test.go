package checker

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"math/big"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/sonaneir/uptime/internal/monitor"
)

// newCertificate creates a self-signed certificate for 127.0.0.1.
func newCertificate(t *testing.T, expires time.Time) (tls.Certificate, *x509.Certificate) {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}

	template := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		NotBefore:    time.Now().Add(-365 * day),
		NotAfter:     expires,
		IPAddresses:  []net.IP{net.IPv4(127, 0, 0, 1)},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatalf("create certificate: %v", err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatalf("parse certificate: %v", err)
	}

	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, cert
}

// serveTLS completes handshakes on a local port and returns its address.
func serveTLS(t *testing.T, cert tls.Certificate) string {
	t.Helper()

	listener := tls.NewListener(listen(t), &tls.Config{Certificates: []tls.Certificate{cert}})
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			// Reading starts the handshake and waits until the client leaves.
			_, _ = conn.Read(make([]byte, 1))
			_ = conn.Close()
		}
	}()

	return listener.Addr().String()
}

func TestTLSChecker(t *testing.T) {
	tests := []struct {
		name       string
		expiresIn  time.Duration
		expiryDays int
		trusted    bool
		wantReason string // prefix; empty means success
	}{
		{name: "valid certificate", expiresIn: 90 * day, trusted: true},
		{name: "expires within the default days", expiresIn: 10*day + time.Hour, trusted: true, wantReason: "certificate expires in 10 days, on "},
		{name: "expires after the configured days", expiresIn: 10 * day, expiryDays: 5, trusted: true},
		{name: "expires within the configured days", expiresIn: 20*day + time.Hour, expiryDays: 30, trusted: true, wantReason: "certificate expires in 20 days, on "},
		{name: "expired certificate", expiresIn: -time.Hour, trusted: true, wantReason: "invalid certificate: "},
		{name: "unknown authority", expiresIn: 90 * day, wantReason: "invalid certificate: "},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			serverCert, root := newCertificate(t, time.Now().Add(tt.expiresIn))
			roots := x509.NewCertPool()
			if tt.trusted {
				roots.AddCert(root)
			}
			checker := &TLSChecker{dialer: &tls.Dialer{Config: &tls.Config{RootCAs: roots}}}
			m := monitor.Monitor{Target: serveTLS(t, serverCert), Timeout: 5 * time.Second, CertExpiryDays: tt.expiryDays}

			result := checker.Check(t.Context(), m)

			if wantSuccess := tt.wantReason == ""; result.Success != wantSuccess {
				t.Errorf("Success = %t, want %t, reason: %q", result.Success, wantSuccess, result.Reason)
			}
			if !strings.HasPrefix(result.Reason, tt.wantReason) {
				t.Errorf("Reason = %q, want prefix %q", result.Reason, tt.wantReason)
			}
		})
	}
}

func TestTLSCheckerTimeout(t *testing.T) {
	// The port is open, but nobody answers the handshake.
	m := monitor.Monitor{Target: listen(t).Addr().String(), Timeout: 50 * time.Millisecond}

	result := NewTLSChecker().Check(t.Context(), m)

	if want := "no response within 50ms"; result.Reason != want {
		t.Errorf("Reason = %q, want %q", result.Reason, want)
	}
}
