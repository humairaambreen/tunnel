// Package client is the half that runs on your machine. It keeps one
// connection open to the relay and, for every stream the relay opens,
// connects to your local app and copies bytes both ways.
package client

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/coder/websocket"
	"github.com/hashicorp/yamux"

	"github.com/humairaambreen/tunnel/internal/link"
	"github.com/humairaambreen/tunnel/internal/target"
)

// Options describes one tunnel.
type Options struct {
	Relay  string        // relay base URL, https://... or wss://...
	Name   string        // wanted name; empty means "give me a random one"
	Key    string        // your private key; proves the name is yours on reconnect
	Target target.Target // local app to expose
}

// Hooks lets the caller show what is happening. Any of them may be nil.
type Hooks struct {
	Ready        func(url string)
	Reconnecting func(err error, wait time.Duration)
	Request      func(method, path string, status int, took time.Duration)
}

// FatalError means retrying will not help (bad name, name taken).
type FatalError struct{ Msg string }

func (e *FatalError) Error() string { return e.Msg }

type runner struct {
	o    Options
	h    Hooks
	name string // sticks after the first connect so reconnects keep the same URL
}

// Run connects and keeps the tunnel alive until ctx is cancelled or a fatal
// error happens. Dropped connections are retried with exponential backoff.
func Run(ctx context.Context, o Options, h Hooks) error {
	r := &runner{o: o, h: h, name: o.Name}
	backoff := time.Second

	for {
		started := time.Now()
		sess, publicURL, err := r.connect(ctx)
		if err == nil {
			if r.h.Ready != nil {
				r.h.Ready(publicURL)
			}
			r.serve(ctx, sess)
			err = errors.New("connection lost")
			if time.Since(started) > time.Minute {
				backoff = time.Second // it was a healthy session, start over
			}
		}
		if ctx.Err() != nil {
			return nil
		}
		var fatal *FatalError
		if errors.As(err, &fatal) {
			return err
		}

		wait := backoff/2 + rand.N(backoff/2+1) // jitter so a relay restart is not a stampede
		if r.h.Reconnecting != nil {
			r.h.Reconnecting(err, wait)
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(wait):
		}
		backoff = min(backoff*2, 30*time.Second)
	}
}

func (r *runner) connect(ctx context.Context) (*yamux.Session, string, error) {
	hs, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	u := strings.TrimRight(r.o.Relay, "/") + link.PathConnect
	if r.name != "" {
		u += "?name=" + url.QueryEscape(r.name)
	}
	hdr := http.Header{}
	hdr.Set("Authorization", "Bearer "+r.o.Key)
	hdr.Set(link.HeaderHost, r.o.Target.Addr())

	ws, resp, err := websocket.Dial(hs, u, &websocket.DialOptions{
		HTTPHeader:      hdr,
		CompressionMode: websocket.CompressionDisabled,
	})
	if err != nil {
		return nil, "", explain(resp, err)
	}
	ws.SetReadLimit(link.MaxMessage)

	sess, err := yamux.Server(websocket.NetConn(ctx, ws, websocket.MessageBinary), link.MuxConfig())
	if err != nil {
		ws.CloseNow()
		return nil, "", err
	}
	r.name = resp.Header.Get(link.HeaderName)
	return sess, resp.Header.Get(link.HeaderURL), nil
}

// explain turns a failed handshake into a sentence a person can act on.
func explain(resp *http.Response, err error) error {
	if resp == nil {
		return fmt.Errorf("cannot reach the relay: %w", err)
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 300))
	msg := strings.TrimSpace(string(body))
	switch resp.StatusCode {
	case http.StatusBadRequest, http.StatusConflict:
		return &FatalError{Msg: msg}
	case http.StatusTooManyRequests:
		return fmt.Errorf("relay says: %s", msg)
	default:
		return fmt.Errorf("relay replied %s", resp.Status)
	}
}

// serve accepts streams until the connection dies.
func (r *runner) serve(ctx context.Context, sess *yamux.Session) {
	defer sess.Close()
	stop := make(chan struct{})
	defer close(stop)
	go func() {
		select {
		case <-ctx.Done():
			sess.Close()
		case <-stop:
		}
	}()

	for {
		stream, err := sess.Accept()
		if err != nil {
			return
		}
		go r.handle(stream)
	}
}
