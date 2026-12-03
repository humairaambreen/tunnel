// Package client is the half that runs on your machine. It keeps a tunnel to
// the server open and forwards each visitor's request to your local app.
//
// There are two ways to reach the server. "http" needs nothing but a Vercel
// deployment: requests arrive on one long streaming response and answers go
// back as POSTs. "ws" talks to the optional Go relay over one multiplexed
// WebSocket, which is faster and also carries WebSockets.
package client

import (
	"context"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/humairaambreen/tunnel/internal/target"
)

// Options describes one tunnel.
type Options struct {
	Mode   string        // "http" or "ws"
	Server string        // site address, used by "http" mode
	Relay  string        // relay address, used by "ws" mode
	Name   string        // wanted name; empty means "give me a random one"
	Key    string        // your private key; proves the name is yours on reconnect
	Target target.Target // local app to expose
}

// Event is one request that went through the tunnel.
type Event struct {
	ID      int
	Time    time.Time
	Method  string
	Path    string
	Status  int
	Took    time.Duration // time until the app started answering
	Visitor string        // "Lahore, PK", when the server knows
	IP      string
	Replay  bool // true for a replay you triggered yourself

	// The fields below are only filled in "http" mode, where the CLI sees whole requests.
	ReqHeader  http.Header
	ReqBody    []byte
	RespHeader http.Header
	RespBody   []byte // first 64 KiB
	BytesIn    int64
	BytesOut   int64
}

// Hooks lets the caller show what is happening. Any of them may be nil.
type Hooks struct {
	Ready        func(url string)
	Reconnecting func(err error, wait time.Duration)
	Request      func(Event)
	// Done reports a response that finished after Request was called.
	Done func(id int, bytesOut int64, total time.Duration)
}

func (h Hooks) ready(url string) {
	if h.Ready != nil {
		h.Ready(url)
	}
}

func (h Hooks) reconnecting(err error, wait time.Duration) {
	if h.Reconnecting != nil {
		h.Reconnecting(err, wait)
	}
}

func (h Hooks) request(e Event) {
	if h.Request != nil {
		h.Request(e)
	}
}

func (h Hooks) done(id int, out int64, total time.Duration) {
	if h.Done != nil {
		h.Done(id, out, total)
	}
}

// FatalError means retrying will not help (bad name, name taken, evicted).
type FatalError struct{ Msg string }

func (e *FatalError) Error() string { return e.Msg }

var eventID atomic.Int64

func nextID() int { return int(eventID.Add(1)) }

// Run connects and keeps the tunnel alive until ctx is cancelled or a fatal
// error happens. Dropped connections are retried with exponential backoff.
func Run(ctx context.Context, o Options, h Hooks) error {
	if o.Mode == "ws" {
		return runWS(ctx, o, h)
	}
	return runHTTP(ctx, o, h)
}
