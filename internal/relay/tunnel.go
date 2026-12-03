package relay

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"sync/atomic"
	"time"

	"github.com/hashicorp/yamux"
)

var errNotReady = errors.New("tunnel is still connecting")

type prefixKey struct{}

// Tunnel is one connected client. Every public request becomes a fresh
// stream on the client's multiplexed connection, so requests never queue
// behind each other and nothing is buffered in between.
type Tunnel struct {
	Name  string
	key   [32]byte // sha256 of the owner's secret
	host  string   // Host header the local app sees, e.g. localhost:3000
	sess  atomic.Pointer[yamux.Session]
	proxy *httputil.ReverseProxy
}

func newTunnel(name string, key [32]byte, host string) *Tunnel {
	t := &Tunnel{Name: name, key: key, host: host}
	t.proxy = &httputil.ReverseProxy{
		Rewrite:        t.rewrite,
		ModifyResponse: t.modifyResponse,
		ErrorHandler:   t.fail,
		Transport: &http.Transport{
			DialContext:           t.open,
			DisableKeepAlives:     true, // one stream per request: cheap, and keeps the client's log exact
			DisableCompression:    true, // pass the browser's Accept-Encoding through untouched
			ResponseHeaderTimeout: 2 * time.Minute,
		},
	}
	return t
}

func (t *Tunnel) close() {
	if s := t.sess.Load(); s != nil {
		s.Close()
	}
}

// open is the "network" the proxy dials: a new stream to the client.
func (t *Tunnel) open(context.Context, string, string) (net.Conn, error) {
	s := t.sess.Load()
	if s == nil {
		return nil, errNotReady
	}
	return s.Open()
}

func (t *Tunnel) rewrite(pr *httputil.ProxyRequest) {
	proto := pr.In.Header.Get("X-Forwarded-Proto")
	if proto == "" {
		proto = "http"
	}
	origHost := pr.In.Header.Get("X-Forwarded-Host")
	if origHost == "" {
		origHost = pr.In.Host
	}

	pr.Out.URL.Scheme = "http"
	pr.Out.URL.Host = t.host
	pr.Out.Host = t.host

	pr.Out.Header["X-Forwarded-For"] = pr.In.Header["X-Forwarded-For"]
	pr.SetXForwarded()
	pr.Out.Header.Set("X-Forwarded-Proto", proto)
	pr.Out.Header.Set("X-Forwarded-Host", origHost)
}

// modifyResponse keeps redirects inside the tunnel. If the app answers
// "Location: /login" while being served under /love/, send the browser to
// /love/login instead of the site root.
func (t *Tunnel) modifyResponse(resp *http.Response) error {
	prefix, _ := resp.Request.Context().Value(prefixKey{}).(string)
	loc := resp.Header.Get("Location")
	if prefix == "" || loc == "" {
		return nil
	}
	u, err := url.Parse(loc)
	if err != nil || (u.Host != "" && !strings.EqualFold(u.Host, t.host)) {
		return nil // somewhere else entirely
	}
	if strings.HasPrefix(u.Path, "/") {
		u.Scheme, u.Host = "", ""
		u.Path = prefix + u.Path
		if u.RawPath != "" {
			u.RawPath = prefix + u.RawPath
		}
		resp.Header.Set("Location", u.String())
	}
	return nil
}

func (t *Tunnel) fail(w http.ResponseWriter, _ *http.Request, err error) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusBadGateway)
	_, _ = w.Write([]byte("Tunnel \"" + t.Name + "\" is connected, but the request failed: " + err.Error() + "\n"))
}
