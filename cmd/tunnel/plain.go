package main

import (
	"fmt"
	"io"
	"os"
	"sync"
	"time"

	"github.com/humairaambreen/tunnel/internal/client"
)

// plain prints a simple scrolling log. Used when output is not a terminal
// (pipes, CI, logs) or when asked for with --plain.
type plain struct {
	mu  sync.Mutex
	out io.Writer
	up  bool
}

func newPlain() *plain { return &plain{out: os.Stderr} }

func (p *plain) ready(url, local string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.up {
		fmt.Fprintln(p.out, "reconnected")
		return
	}
	p.up = true
	fmt.Fprintf(p.out, "tunnel %s\n\nForwarding  %s -> %s\nCtrl+C to stop\n\n", version, url, local)
}

func (p *plain) reconnecting(err error, wait time.Duration) {
	p.mu.Lock()
	defer p.mu.Unlock()
	fmt.Fprintf(p.out, "connection problem: %v, retrying in %s\n", err, wait.Round(100*time.Millisecond))
}

func (p *plain) request(e client.Event) {
	p.mu.Lock()
	defer p.mu.Unlock()
	from := ""
	if e.Visitor != "" {
		from = "  " + e.Visitor
	}
	fmt.Fprintf(p.out, "%s  %-7s %s  %d  %s%s\n", e.Time.Format("15:04:05"), e.Method, e.Path, e.Status, e.Took.Round(time.Millisecond), from)
}

func fail(err error) {
	fmt.Fprintf(os.Stderr, "error: %v\n", err)
}
