package checker

import (
	"bytes"
	"context"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/sonaneir/uptime/internal/monitor"
)

// dnsChecker returns a checker that asks a local DNS server. The server knows only
// the name "up.test" and leaves requests without an answer if silent is true.
func dnsChecker(t *testing.T, silent bool) *DNSChecker {
	t.Helper()

	var config net.ListenConfig
	server, err := config.ListenPacket(t.Context(), "udp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { _ = server.Close() })

	go func() {
		buf := make([]byte, 1500)
		for {
			n, client, err := server.ReadFrom(buf)
			if err != nil {
				return
			}
			if !silent {
				_, _ = server.WriteTo(dnsAnswer(buf[:n]), client)
			}
		}
	}()

	return &DNSChecker{resolver: &net.Resolver{
		PreferGo: true,
		Dial: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var dialer net.Dialer
			return dialer.DialContext(ctx, "udp", server.LocalAddr().String())
		},
	}}
}

// dnsAnswer builds a DNS response: a 12-byte header, the question and at most one record.
func dnsAnswer(query []byte) []byte {
	const headerLen = 12

	// The question is a name that ends with a zero byte, then 2 bytes of type and 2 of class.
	nameEnd := headerLen + bytes.IndexByte(query[headerLen:], 0) + 1
	name := query[headerLen:nameEnd]
	isTypeA := query[nameEnd+1] == 1

	answer := bytes.Clone(query[:nameEnd+4])
	answer[2] |= 0x80                          // this is a response
	answer[3] = 0x80                           // recursion available, no error
	copy(answer[6:], []byte{0, 0, 0, 0, 0, 0}) // no records yet

	switch {
	case !bytes.Equal(name, []byte("\x02up\x04test\x00")):
		answer[3] |= 3 // no such name
	case isTypeA:
		answer[7] = 1 // one record: same name, type A, class IN, TTL 60, 127.0.0.1
		answer = append(answer, 0xc0, headerLen, 0, 1, 0, 1, 0, 0, 0, 60, 0, 4, 127, 0, 0, 1)
	}

	return answer
}

func TestDNSCheckerKnownName(t *testing.T) {
	m := monitor.Monitor{Target: "up.test", Timeout: time.Second}

	result := dnsChecker(t, false).Check(t.Context(), m)

	if !result.Success {
		t.Errorf("Success = false, want true, reason: %q", result.Reason)
	}
}

func TestDNSCheckerUnknownName(t *testing.T) {
	m := monitor.Monitor{Target: "down.test", Timeout: time.Second}

	result := dnsChecker(t, false).Check(t.Context(), m)

	if result.Success {
		t.Error("Success = true, want false")
	}
	if !strings.HasPrefix(result.Reason, "DNS lookup failed: ") || !strings.HasSuffix(result.Reason, "no such host") {
		t.Errorf("Reason = %q, want a failed lookup with no such host", result.Reason)
	}
}

func TestDNSCheckerTimeout(t *testing.T) {
	m := monitor.Monitor{Target: "up.test", Timeout: 50 * time.Millisecond}

	result := dnsChecker(t, true).Check(t.Context(), m)

	if want := "no response within 50ms"; result.Reason != want {
		t.Errorf("Reason = %q, want %q", result.Reason, want)
	}
}
