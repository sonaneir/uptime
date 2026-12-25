package checker

import (
	"context"
	"net"

	"github.com/sonaneir/uptime/internal/monitor"
)

// TCPChecker checks that a port accepts connections. The target is host:port.
type TCPChecker struct {
	dialer *net.Dialer
}

// NewTCPChecker returns a TCP checker.
func NewTCPChecker() *TCPChecker {
	return &TCPChecker{dialer: &net.Dialer{}}
}

// Check opens a connection to the monitor target and closes it.
func (c *TCPChecker) Check(ctx context.Context, m monitor.Monitor) monitor.CheckResult {
	return runProbe(ctx, m, func(ctx context.Context) string {
		conn, err := c.dialer.DialContext(ctx, "tcp", m.Target)
		if err != nil {
			return failureReason(ctx, m, "connection", err)
		}
		_ = conn.Close()

		return ""
	})
}
