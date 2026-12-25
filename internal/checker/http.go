package checker

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/sonaneir/uptime/internal/monitor"
)

// HTTPChecker checks a target with an HTTP GET request.
type HTTPChecker struct {
	client *http.Client
}

// NewHTTPChecker returns a checker that reuses connections between checks.
func NewHTTPChecker() *HTTPChecker {
	return &HTTPChecker{client: &http.Client{}}
}

// Check requests the monitor target and compares the response status with the expected one.
func (c *HTTPChecker) Check(ctx context.Context, m monitor.Monitor) monitor.CheckResult {
	start := time.Now()
	reason := c.request(ctx, m)

	return monitor.CheckResult{
		MonitorID: m.ID,
		CheckedAt: start,
		Duration:  time.Since(start),
		Success:   reason == "",
		Reason:    reason,
	}
}

// request returns the reason of a failure, or an empty string on success.
func (c *HTTPChecker) request(ctx context.Context, m monitor.Monitor) string {
	ctx, cancel := context.WithTimeout(ctx, m.Timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, m.Target, nil)
	if err != nil {
		return fmt.Sprintf("invalid request: %v", err)
	}

	resp, err := c.client.Do(req)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return fmt.Sprintf("no response within %s", m.Timeout)
		}

		var urlErr *url.Error
		if errors.As(err, &urlErr) {
			err = urlErr.Err
		}

		return fmt.Sprintf("connection failed: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()

	want := m.ExpectedStatus
	if want == 0 {
		want = http.StatusOK
	}

	if resp.StatusCode != want {
		return fmt.Sprintf("got status %d, want %d", resp.StatusCode, want)
	}

	return ""
}
