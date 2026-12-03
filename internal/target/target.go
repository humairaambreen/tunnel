// Package target turns whatever a person types after "tunnel" into
// something we can dial: "3000", ":3000", "localhost:3000",
// "http://localhost:3000", "https://127.0.0.1:8443" and so on.
package target

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
)

// Target is a local service that traffic gets forwarded to.
type Target struct {
	Host string
	Port string
	TLS  bool
}

// Addr returns host:port, with IPv6 brackets when needed.
func (t Target) Addr() string { return net.JoinHostPort(t.Host, t.Port) }

// String returns the target as a URL, e.g. http://localhost:3000.
func (t Target) String() string {
	scheme := "http"
	if t.TLS {
		scheme = "https"
	}
	return scheme + "://" + t.Addr()
}

// Parse understands a bare port, host:port, or a full http(s) URL.
// Any path in a URL is ignored: a tunnel exposes the whole server.
func Parse(raw string) (Target, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return Target{}, errors.New("no port or URL given")
	}
	if isDigits(s) {
		return fromPort(s)
	}
	if strings.HasPrefix(s, ":") && isDigits(s[1:]) {
		return fromPort(s[1:])
	}
	if !strings.Contains(s, "://") {
		s = "http://" + s
	}

	u, err := url.Parse(s)
	if err != nil {
		return Target{}, fmt.Errorf("cannot read %q as a port or URL", raw)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return Target{}, fmt.Errorf("unsupported scheme %q (use http or https)", u.Scheme)
	}

	t := Target{Host: u.Hostname(), Port: u.Port(), TLS: u.Scheme == "https"}
	if t.Host == "" {
		t.Host = "localhost"
	}
	if t.Port == "" {
		t.Port = "80"
		if t.TLS {
			t.Port = "443"
		}
	}
	if err := checkPort(t.Port); err != nil {
		return Target{}, err
	}
	return t, nil
}

func fromPort(p string) (Target, error) {
	if err := checkPort(p); err != nil {
		return Target{}, err
	}
	return Target{Host: "localhost", Port: p}, nil
}

func checkPort(p string) error {
	n, err := strconv.Atoi(p)
	if err != nil || n < 1 || n > 65535 {
		return fmt.Errorf("port %q is not between 1 and 65535", p)
	}
	return nil
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
