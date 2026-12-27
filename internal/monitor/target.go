package monitor

import (
	"errors"
	"net"
	"net/url"
	"strconv"
	"strings"
)

// Target errors. They tell what the target of each monitor type must look like.
var (
	ErrTargetNotURL      = errors.New("must be a URL like https://example.com")
	ErrTargetNotHostPort = errors.New("must be a host and a port like example.com:443")
	ErrTargetNotHost     = errors.New("must be a host name like example.com")
)

// validateTarget checks the format only: it does not connect to the target.
func validateTarget(t Type, target string) error {
	switch t {
	case TypeHTTP:
		u, err := url.Parse(target)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
			return ErrTargetNotURL
		}
	case TypeTCP, TypeTLS:
		host, port, err := net.SplitHostPort(target)
		if err != nil || host == "" {
			return ErrTargetNotHostPort
		}

		if n, err := strconv.ParseUint(port, 10, 16); err != nil || n == 0 {
			return ErrTargetNotHostPort
		}
	case TypeDNS:
		if strings.ContainsAny(target, ":/ ") {
			return ErrTargetNotHost
		}
	}

	return nil
}
