// Package relay is the server half: it accepts tunnel connections from
// clients and forwards public HTTP traffic down them.
package relay

import (
	"context"
	"crypto/sha256"
	"log"
	"net"
	"net/http"
	"strings"

	"github.com/coder/websocket"
	"github.com/hashicorp/yamux"

	"github.com/humairaambreen/tunnel/internal/link"
	"github.com/humairaambreen/tunnel/internal/names"
)

// Config is what an operator can tune, normally through environment variables.
type Config struct {
	// PublicURL is the address people visit, e.g. https://mytunnel.vercel.app.
	// When empty it is derived from the incoming request.
	PublicURL string
	// TrustProxy makes the relay believe X-Forwarded-For. Turn it on only
	// when the relay really sits behind a proxy such as Render or Fly.
	TrustProxy bool
	// MaxPerIP is how many tunnels one address may hold open at once.
	MaxPerIP int
}

// Server is the relay.
type Server struct {
	cfg   Config
	reg   *Registry
	rate  *limiter
	conns *counter
}

// New builds a relay server.
func New(cfg Config) *Server {
	if cfg.MaxPerIP <= 0 {
		cfg.MaxPerIP = 5
	}
	cfg.PublicURL = strings.TrimRight(cfg.PublicURL, "/")
	return &Server{
		cfg:   cfg,
		reg:   NewRegistry(),
		rate:  newLimiter(0.5, 10), // 10 connects at once, then one every 2s
		conns: newCounter(),
	}
}

// Handler serves everything: tunnel connections, health, and public traffic.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc(link.PathConnect, s.connect)
	mux.HandleFunc("/_health", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("ok\n"))
	})
	mux.HandleFunc("/", s.public)
	return mux
}

// connect upgrades a client to a WebSocket and runs the multiplexer on it
// until the client goes away.
func (s *Server) connect(w http.ResponseWriter, r *http.Request) {
	ip := s.clientIP(r)
	if !s.rate.Allow(ip) {
		http.Error(w, "too many connection attempts, slow down", http.StatusTooManyRequests)
		return
	}

	secret := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	if len(secret) < 32 {
		http.Error(w, "missing client key", http.StatusBadRequest)
		return
	}
	host := r.Header.Get(link.HeaderHost)
	if host == "" || len(host) > 253 || strings.ContainsAny(host, " /\\\t") {
		http.Error(w, "bad "+link.HeaderHost+" header", http.StatusBadRequest)
		return
	}
	want := strings.ToLower(r.URL.Query().Get("name"))
	if want != "" {
		if err := names.Validate(want); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
	}

	if !s.conns.Acquire(ip, s.cfg.MaxPerIP) {
		http.Error(w, "too many tunnels open from your address", http.StatusTooManyRequests)
		return
	}
	defer s.conns.Release(ip)

	t, err := s.claim(want, sha256.Sum256([]byte(secret)), host)
	if err != nil {
		http.Error(w, "that name is already in use, pick another", http.StatusConflict)
		return
	}
	defer s.reg.Release(t)

	w.Header().Set(link.HeaderName, t.Name)
	w.Header().Set(link.HeaderURL, s.publicBase(r)+"/"+t.Name)
	ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{CompressionMode: websocket.CompressionDisabled})
	if err != nil {
		return // Accept already replied
	}
	defer ws.CloseNow()
	ws.SetReadLimit(link.MaxMessage)

	conn := websocket.NetConn(context.Background(), ws, websocket.MessageBinary)
	sess, err := yamux.Client(conn, link.MuxConfig())
	if err != nil {
		log.Printf("mux setup for %s failed: %v", t.Name, err)
		return
	}
	t.sess.Store(sess)
	log.Printf("up   %-20s %s -> %s (%d live)", t.Name, ip, host, s.reg.Count())

	<-sess.CloseChan()
	t.close()
	log.Printf("down %-20s", t.Name)
}

// claim registers a tunnel, picking a random free name if none was asked for.
func (s *Server) claim(want string, key [32]byte, host string) (*Tunnel, error) {
	attempts := 1
	if want == "" {
		attempts = 8
	}
	for i := 0; i < attempts; i++ {
		name := want
		if name == "" {
			name = names.Random()
		}
		t := newTunnel(name, key, host)
		old, err := s.reg.Claim(t)
		if err == nil {
			if old != nil {
				old.close() // same owner reconnecting: drop the stale session
			}
			return t, nil
		}
	}
	return nil, errTaken
}

func (s *Server) publicBase(r *http.Request) string {
	if s.cfg.PublicURL != "" {
		return s.cfg.PublicURL
	}
	scheme := "http"
	if r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https" {
		scheme = "https"
	}
	return scheme + "://" + r.Host
}

// clientIP is the address used for rate limits. Behind exactly one trusted
// proxy the last X-Forwarded-For entry is the one that proxy added, so it
// cannot be forged by the client.
func (s *Server) clientIP(r *http.Request) string {
	if s.cfg.TrustProxy {
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			parts := strings.Split(xff, ",")
			return strings.TrimSpace(parts[len(parts)-1])
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
