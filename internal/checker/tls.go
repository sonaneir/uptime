package checker

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"time"

	"github.com/sonaneir/uptime/internal/monitor"
)

const (
	day                   = 24 * time.Hour
	defaultCertExpiryDays = 14
)

// TLSChecker checks that a certificate is valid and does not expire soon. The target is host:port.
type TLSChecker struct {
	dialer *tls.Dialer
}

// NewTLSChecker returns a checker that trusts the root certificates of the system.
func NewTLSChecker() *TLSChecker {
	return &TLSChecker{dialer: &tls.Dialer{}}
}

// Check performs a TLS handshake with the monitor target and inspects its certificate.
func (c *TLSChecker) Check(ctx context.Context, m monitor.Monitor) monitor.CheckResult {
	return runProbe(ctx, m, func(ctx context.Context) string {
		conn, err := c.dialer.DialContext(ctx, "tcp", m.Target)
		if err != nil {
			var certErr *tls.CertificateVerificationError
			if errors.As(err, &certErr) {
				return fmt.Sprintf("invalid certificate: %v", certErr.Err)
			}

			return failureReason(ctx, m, "connection", err)
		}
		defer func() { _ = conn.Close() }()

		tlsConn, ok := conn.(*tls.Conn)
		if !ok {
			return "connection is not TLS"
		}

		minDays := m.CertExpiryDays
		if minDays == 0 {
			minDays = defaultCertExpiryDays
		}

		// The server certificate always comes first, before the ones that signed it.
		expires := tlsConn.ConnectionState().PeerCertificates[0].NotAfter
		if left := time.Until(expires); left < time.Duration(minDays)*day {
			return fmt.Sprintf("certificate expires in %d days, on %s", int(left/day), expires.UTC().Format(time.DateOnly))
		}

		return ""
	})
}
