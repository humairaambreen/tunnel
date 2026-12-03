package client

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"time"

	"github.com/humairaambreen/tunnel/internal/target"
)

// Replay sends a request you already saw to your local app again, directly
// (not through the tunnel), and returns what happened. Handy while fixing a
// bug: tweak the code, press one key, see the same request run again.
func Replay(ctx context.Context, t target.Target, ev Event) Event {
	began := time.Now()
	out := Event{ID: nextID(), Time: began, Method: ev.Method, Path: ev.Path, ReqHeader: ev.ReqHeader, ReqBody: ev.ReqBody,
		BytesIn: ev.BytesIn, Visitor: "replay", Replay: true}

	scheme := "http"
	if t.TLS {
		scheme = "https"
	}
	req, err := http.NewRequestWithContext(ctx, ev.Method, scheme+"://"+t.Addr()+ev.Path, bytes.NewReader(ev.ReqBody))
	if err != nil {
		return out
	}
	for k, vs := range ev.ReqHeader {
		for _, v := range vs {
			req.Header.Add(k, v)
		}
	}
	req.Host = t.Addr()

	resp, err := newLocal(t).Do(req)
	if err != nil {
		out.Status, out.Took = http.StatusBadGateway, time.Since(began)
		return out
	}
	defer resp.Body.Close()

	out.Status, out.Took, out.RespHeader = resp.StatusCode, time.Since(began), resp.Header.Clone()
	out.RespBody, _ = io.ReadAll(io.LimitReader(resp.Body, bodyKeep))
	n, _ := io.Copy(io.Discard, resp.Body)
	out.BytesOut = int64(len(out.RespBody)) + n
	return out
}
