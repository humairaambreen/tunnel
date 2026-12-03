package client

import (
	"crypto/tls"
	"net"
	"net/http"
	"time"

	"github.com/humairaambreen/tunnel/internal/target"
)

// bodyKeep is how much of a response body the inspector remembers.
const bodyKeep = 64 << 10

// newLocal returns an HTTP client for talking to your own app. It never
// follows redirects (the visitor's browser does that) and never decompresses
// (the visitor's browser asked for the encoding it wants).
func newLocal(t target.Target) *http.Client {
	d := &net.Dialer{Timeout: 3 * time.Second}
	tr := &http.Transport{
		DialContext:         d.DialContext,
		DisableCompression:  true,
		MaxIdleConnsPerHost: 32,
		IdleConnTimeout:     30 * time.Second,
		// Local dev servers almost always use a self-signed cert, so only
		// loopback addresses skip verification. Remote hosts are verified.
		TLSClientConfig: &tls.Config{InsecureSkipVerify: isLoopback(t.Host)}, //nolint:gosec
	}
	return &http.Client{
		Transport:     tr,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}
