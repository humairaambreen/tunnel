package main

import (
	"fmt"
	"io"
	"os"
	"sync"
	"time"
)

// ui prints the banner and the live request log.
type ui struct {
	mu    sync.Mutex
	out   io.Writer
	color bool
	up    bool // true after the first successful connect
}

func newUI() *ui {
	return &ui{out: os.Stderr, color: wantColor()}
}

// wantColor is conservative: only for real terminals, never with NO_COLOR,
// and on Windows only where we know ANSI is understood (Windows Terminal etc).
func wantColor() bool {
	if os.Getenv("NO_COLOR") != "" {
		return false
	}
	if fi, err := os.Stderr.Stat(); err != nil || fi.Mode()&os.ModeCharDevice == 0 {
		return false
	}
	if os.PathSeparator == '\\' {
		return os.Getenv("WT_SESSION") != "" || os.Getenv("TERM") != "" || os.Getenv("ANSICON") != ""
	}
	return os.Getenv("TERM") != "dumb"
}

func (u *ui) paint(code, s string) string {
	if !u.color {
		return s
	}
	return "\x1b[" + code + "m" + s + "\x1b[0m"
}

func (u *ui) ready(publicURL, local string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.up {
		fmt.Fprintln(u.out, u.paint("32", "  reconnected"))
		return
	}
	u.up = true
	fmt.Fprintf(u.out, "\n  %s %s\n\n", u.paint("1", "tunnel"), u.paint("2", version))
	fmt.Fprintf(u.out, "  %-11s %s  %s  %s\n", "Forwarding", u.paint("1;36", publicURL), u.paint("2", "->"), local)
	fmt.Fprintf(u.out, "  %-11s Ctrl+C to stop\n\n", "")
}

func (u *ui) reconnecting(err error, wait time.Duration) {
	u.mu.Lock()
	defer u.mu.Unlock()
	fmt.Fprintf(u.out, "  %s %v, retrying in %s\n", u.paint("33", "connection problem:"), err, wait.Round(100*time.Millisecond))
}

func (u *ui) request(method, path string, status int, took time.Duration) {
	u.mu.Lock()
	defer u.mu.Unlock()

	if len(path) > 64 {
		path = path[:61] + "..."
	}
	code := fmt.Sprintf("%3d", status)
	switch {
	case status >= 500 || status == 0:
		code = u.paint("31", code)
	case status >= 400:
		code = u.paint("33", code)
	case status >= 300:
		code = u.paint("36", code)
	default:
		code = u.paint("32", code)
	}
	fmt.Fprintf(u.out, "  %s  %-7s %-*s %s  %s\n",
		u.paint("2", time.Now().Format("15:04:05")), method, padTo(path), path, code, u.paint("2", took.Round(time.Millisecond).String()))
}

// padTo keeps columns tidy for short paths without ever truncating long ones.
func padTo(path string) int { return max(len(path), 24) }

func (u *ui) fail(err error) {
	fmt.Fprintf(os.Stderr, "%s %v\n", u.paint("31", "error:"), err)
}
