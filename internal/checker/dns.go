package checker

import (
	"context"
	"net"

	"github.com/sonaneir/uptime/internal/monitor"
)

// DNSChecker checks that a name has at least one IP address. The target is a host name.
type DNSChecker struct {
	resolver *net.Resolver
}

// NewDNSChecker returns a checker that uses the DNS servers of the system.
func NewDNSChecker() *DNSChecker {
	return &DNSChecker{resolver: &net.Resolver{}}
}

// Check resolves the monitor target.
func (c *DNSChecker) Check(ctx context.Context, m monitor.Monitor) monitor.CheckResult {
	return runProbe(ctx, m, func(ctx context.Context) string {
		if _, err := c.resolver.LookupHost(ctx, m.Target); err != nil {
			return failureReason(ctx, m, "DNS lookup", err)
		}

		return ""
	})
}
