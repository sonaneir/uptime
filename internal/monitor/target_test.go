package monitor

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestValidateTarget(t *testing.T) {
	tests := []struct {
		monitorType Type
		target      string
		wantErr     error
	}{
		{TypeHTTP, "https://example.com/health?full=1", nil},
		{TypeHTTP, "http://localhost:8080", nil},
		{TypeHTTP, "example.com", ErrTargetNotURL},
		{TypeHTTP, "ftp://example.com", ErrTargetNotURL},
		{TypeHTTP, "https://", ErrTargetNotURL},
		{TypeTCP, "example.com:5432", nil},
		{TypeTCP, "[::1]:5432", nil},
		{TypeTCP, "example.com", ErrTargetNotHostPort},
		{TypeTCP, ":5432", ErrTargetNotHostPort},
		{TypeTLS, "example.com:https", ErrTargetNotHostPort},
		{TypeTLS, "example.com:70000", ErrTargetNotHostPort},
		{TypeDNS, "example.com", nil},
		{TypeDNS, "https://example.com", ErrTargetNotHost},
		{TypeDNS, "example.com:53", ErrTargetNotHost},
	}

	for _, tt := range tests {
		t.Run(string(tt.monitorType)+" "+tt.target, func(t *testing.T) {
			m := validMonitor()
			m.Type, m.Target = tt.monitorType, tt.target

			assert.ErrorIs(t, m.Validate(), tt.wantErr)
		})
	}
}
