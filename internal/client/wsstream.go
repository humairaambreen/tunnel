package client

import (
	"bufio"
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// handle connects one relay stream to the local app. It is a plain byte
// pipe, so normal requests, uploads, streaming, SSE and WebSockets all work
// without this code knowing anything about them. It peeks at the first line
// in each direction only to be able to log "GET /path 200 12ms".
func (r *runner) handle(stream net.Conn) {
	began := time.Now()
	defer stream.Close()

	local, err := r.dialLocal()
	if err != nil {
		writeBadGateway(stream, r.o.Target.String())
		r.report("-", "-", 502, began)
		return
	}
	defer local.Close()

	var requestLine atomic.Value // string, set once the request's first line is read
	go func() {
		in := bufio.NewReaderSize(stream, 16<<10)
		line, err := in.ReadSlice('\n')
		if len(line) > 0 {
			requestLine.Store(string(line))
			if _, werr := local.Write(line); werr != nil {
				return
			}
		}
		if err == nil || err == bufio.ErrBufferFull {
			_, _ = io.Copy(local, in)
		}
		if cw, ok := local.(interface{ CloseWrite() error }); ok {
			_ = cw.CloseWrite()
		}
	}()

	out := bufio.NewReaderSize(local, 16<<10)
	status, err := out.ReadSlice('\n')
	if len(status) > 0 {
		line, _ := requestLine.Load().(string)
		method, path := splitRequestLine(line)
		r.report(method, path, parseStatus(status), began)
		if _, werr := stream.Write(status); werr != nil {
			return
		}
	}
	if err == nil || err == bufio.ErrBufferFull {
		_, _ = io.Copy(stream, out)
	}
}

func (r *runner) report(method, path string, status int, began time.Time) {
	r.h.request(Event{ID: nextID(), Time: began, Method: method, Path: path, Status: status, Took: time.Since(began)})
}

func (r *runner) dialLocal() (net.Conn, error) {
	t := r.o.Target
	d := &net.Dialer{Timeout: 3 * time.Second}
	if !t.TLS {
		return d.Dial("tcp", t.Addr())
	}
	return tls.DialWithDialer(d, "tcp", t.Addr(), &tls.Config{
		ServerName: t.Host,
		// Local dev servers almost always use a self-signed cert, so only
		// loopback addresses skip verification. Remote hosts are verified.
		InsecureSkipVerify: isLoopback(t.Host), //nolint:gosec
	})
}

func isLoopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// writeBadGateway is what the visitor sees when nothing listens locally.
func writeBadGateway(w io.Writer, target string) {
	body := fmt.Sprintf("Tunnel is up, but nothing is answering on %s.\nStart your app and reload.\n", target)
	fmt.Fprintf(w, "HTTP/1.1 502 Bad Gateway\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Length: %d\r\nConnection: close\r\n\r\n%s", len(body), body)
}

// "GET /a/b?x=1 HTTP/1.1\r\n" -> "GET", "/a/b?x=1"
func splitRequestLine(line string) (method, path string) {
	f := strings.Fields(line)
	if len(f) < 2 {
		return "-", "-"
	}
	return f[0], f[1]
}

// "HTTP/1.1 200 OK\r\n" -> 200
func parseStatus(line []byte) int {
	f := strings.Fields(string(line))
	if len(f) < 2 {
		return 0
	}
	n, _ := strconv.Atoi(f[1])
	return n
}
