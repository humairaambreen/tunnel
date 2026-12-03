package relay

import (
	"context"
	"net/http"
	"net/url"
	"strings"
)

const cookieName = "tn"

// public handles everything that is not the tunnel protocol: browsers,
// curl, webhooks. It finds the tunnel for the request and proxies to it.
func (s *Server) public(w http.ResponseWriter, r *http.Request) {
	t, seg, rest := s.route(r)
	if t == nil {
		notFound(w, r)
		return
	}

	prefix := ""
	if seg != "" { // the URL was /name/...: strip the name before forwarding
		prefix = "/" + seg
		if rest == "/" && !strings.HasSuffix(r.URL.Path, "/") && (r.Method == http.MethodGet || r.Method == http.MethodHead) {
			// /love -> /love/ so relative links in the page resolve inside the tunnel
			u := *r.URL
			u.Path += "/"
			http.Redirect(w, r, u.String(), http.StatusPermanentRedirect)
			return
		}
		r.URL.Path = rest
		r.URL.RawPath = strings.TrimPrefix(r.URL.RawPath, prefix)
		if c, err := r.Cookie(cookieName); err != nil || c.Value != seg {
			http.SetCookie(w, &http.Cookie{Name: cookieName, Value: seg, Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode})
		}
	}

	ctx := context.WithValue(r.Context(), prefixKey{}, prefix)
	t.proxy.ServeHTTP(w, r.WithContext(ctx))
}

// route works out which tunnel a request belongs to, in this order:
//
//  1. /name/...        the normal case; the name is stripped before forwarding
//  2. cookie "tn"      so an app's absolute links like /static/app.js keep working
//  3. Referer path     same idea, for the very first sub-request before the cookie lands
//
// seg is non-empty only for case 1, and rest is the path left after the name.
func (s *Server) route(r *http.Request) (t *Tunnel, seg, rest string) {
	seg, rest = splitFirst(r.URL.Path)
	if t = s.reg.Get(seg); t != nil {
		return t, seg, rest
	}
	if c, err := r.Cookie(cookieName); err == nil {
		if t = s.reg.Get(c.Value); t != nil {
			return t, "", r.URL.Path
		}
	}
	if u, err := url.Parse(r.Referer()); err == nil && u.Host == r.Host {
		refSeg, _ := splitFirst(u.Path)
		if t = s.reg.Get(refSeg); t != nil {
			return t, "", r.URL.Path
		}
	}
	return nil, "", ""
}

// splitFirst("/love/a/b") returns ("love", "/a/b"); splitFirst("/love") returns ("love", "/").
func splitFirst(p string) (first, rest string) {
	p = strings.TrimPrefix(p, "/")
	first, rest, found := strings.Cut(p, "/")
	if !found {
		return first, "/"
	}
	return first, "/" + rest
}

func notFound(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusNotFound)
	if r.URL.Path == "/" {
		_, _ = w.Write([]byte("This is a tunnel relay. Run `tunnel 3000` to get a public URL for localhost:3000.\n"))
		return
	}
	_, _ = w.Write([]byte("No tunnel here. It may be offline, or the name is wrong.\n"))
}
