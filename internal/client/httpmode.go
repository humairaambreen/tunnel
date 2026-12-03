package client

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	chunkSize   = 384 << 10 // answer pieces are about this big
	chunkWindow = 8 * time.Millisecond
	inFlight    = 4 // pieces of one answer uploaded at once
	staleAfter  = 30 * time.Second
	idleAfter   = 10 * time.Minute // with no visitors for this long, poll more slowly
)

// job is one line from /api/connect.
type job struct {
	Ping    int        `json:"ping"`
	Ready   int        `json:"ready"`
	Evicted int        `json:"evicted"`
	ID      string     `json:"id"`
	Method  string     `json:"method"`
	Path    string     `json:"path"`
	Headers [][]string `json:"headers"`
	Body    string     `json:"body"`
	At      int64      `json:"at"`
	From    *struct {
		IP      string `json:"ip"`
		Country string `json:"country"`
		Region  string `json:"region"`
		City    string `json:"city"`
	} `json:"from"`
}

type httpRunner struct {
	o        Options
	h        Hooks
	base     string
	name     string
	local    *http.Client
	api      *http.Client // for short calls
	stream   *http.Client // for the long-lived connect request
	lastUsed atomic.Int64 // unix nanos of the last visitor, for automatic idle mode
}

func runHTTP(ctx context.Context, o Options, h Hooks) error {
	r := &httpRunner{
		o:      o,
		h:      h,
		base:   strings.TrimRight(o.Server, "/"),
		name:   o.Name,
		local:  newLocal(o.Target),
		api:    &http.Client{Timeout: 60 * time.Second},
		stream: &http.Client{},
	}
	r.lastUsed.Store(time.Now().UnixNano())

	publicURL, err := r.claimWithRetry(ctx)
	if err != nil {
		if ctx.Err() != nil {
			return nil
		}
		return err
	}
	defer r.release()

	backoff := time.Second
	announced := false
	for {
		started := time.Now()
		err := r.pull(ctx, func() {
			announced = true
			r.h.ready(publicURL)
		}, !announced)
		if ctx.Err() != nil {
			return nil
		}
		var fatal *FatalError
		if errors.As(err, &fatal) {
			return err
		}
		if err == nil {
			// The server ends each stream after a few minutes on purpose. Reconnect straight away.
			backoff = time.Second
			continue
		}
		if time.Since(started) > time.Minute {
			backoff = time.Second
		}
		wait := backoff/2 + rand.N(backoff/2+1)
		r.h.reconnecting(err, wait)
		announced = false
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(wait):
		}
		backoff = min(backoff*2, 30*time.Second)
	}
}

// claimWithRetry asks for the name, retrying while the server is unreachable.
func (r *httpRunner) claimWithRetry(ctx context.Context) (string, error) {
	backoff := time.Second
	for {
		publicURL, err := r.claim(ctx)
		var fatal *FatalError
		if err == nil || errors.As(err, &fatal) || ctx.Err() != nil {
			return publicURL, err
		}
		wait := backoff/2 + rand.N(backoff/2+1)
		r.h.reconnecting(err, wait)
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(wait):
		}
		backoff = min(backoff*2, 30*time.Second)
	}
}

func (r *httpRunner) claim(ctx context.Context) (string, error) {
	payload, _ := json.Marshal(map[string]string{"name": r.name})
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, r.base+"/api/claim", bytes.NewReader(payload))
	req.Header.Set("Authorization", "Bearer "+r.o.Key)
	req.Header.Set("Content-Type", "application/json")

	resp, err := r.api.Do(req)
	if err != nil {
		return "", fmt.Errorf("cannot reach %s: %w", r.base, err)
	}
	defer resp.Body.Close()

	var out struct {
		Name  string `json:"name"`
		URL   string `json:"url"`
		Error string `json:"error"`
	}
	_ = json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&out)
	switch {
	case resp.StatusCode == http.StatusOK:
		r.name = out.Name
		return out.URL, nil
	case resp.StatusCode == http.StatusBadRequest || resp.StatusCode == http.StatusConflict || resp.StatusCode == http.StatusTooManyRequests:
		return "", &FatalError{Msg: firstNonEmpty(out.Error, resp.Status)}
	default:
		return "", fmt.Errorf("server replied %s %s", resp.Status, out.Error)
	}
}

// release gives the name back so the next person can have it straight away.
func (r *httpRunner) release() {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodDelete, r.base+"/api/claim?name="+url.QueryEscape(r.name), nil)
	req.Header.Set("Authorization", "Bearer "+r.o.Key)
	if resp, err := r.api.Do(req); err == nil {
		resp.Body.Close()
	}
}

// pull holds one streaming request open and handles every job on it until it ends.
func (r *httpRunner) pull(ctx context.Context, onReady func(), first bool) error {
	q := url.Values{"name": {r.name}}
	if time.Since(time.Unix(0, r.lastUsed.Load())) > idleAfter {
		q.Set("idle", "1") // automatic idle mode: ask the server to check less often
	}
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, r.base+"/api/connect?"+q.Encode(), nil)
	req.Header.Set("Authorization", "Bearer "+r.o.Key)

	resp, err := r.stream.Do(req)
	if err != nil {
		return fmt.Errorf("cannot reach %s: %w", r.base, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusConflict {
		return &FatalError{Msg: "this name was given to someone else because it sat unused for too long"}
	}
	if resp.StatusCode != http.StatusOK {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 300))
		return fmt.Errorf("server replied %s %s", resp.Status, strings.TrimSpace(string(msg)))
	}

	in := bufio.NewReaderSize(resp.Body, 64<<10)
	for {
		line, err := in.ReadBytes('\n')
		if len(line) > 1 {
			var j job
			if json.Unmarshal(line, &j) == nil {
				switch {
				case j.Evicted == 1:
					return &FatalError{Msg: "this name was given to someone else because it sat unused for too long"}
				case j.Ready == 1:
					if first {
						onReady()
					}
				case j.ID != "":
					go r.serve(ctx, j)
				}
			}
		}
		if err != nil {
			if errors.Is(err, io.EOF) || ctx.Err() != nil {
				return nil
			}
			return err
		}
	}
}

// serve answers one visitor: run their request against the local app and upload the reply.
func (r *httpRunner) serve(ctx context.Context, j job) {
	if time.Since(time.UnixMilli(j.At)) > staleAfter {
		return // the visitor has already given up
	}
	began := time.Now()
	r.lastUsed.Store(began.UnixNano())

	body, _ := base64.StdEncoding.DecodeString(j.Body)
	ev := Event{ID: nextID(), Time: began, Method: j.Method, Path: j.Path, ReqBody: body, BytesIn: int64(len(body)), ReqHeader: http.Header{}}
	for _, kv := range j.Headers {
		if len(kv) == 2 {
			ev.ReqHeader.Add(kv[0], kv[1])
		}
	}
	if j.From != nil {
		ev.IP = j.From.IP
		ev.Visitor = place(j.From.City, j.From.Region, j.From.Country)
	}

	scheme := "http"
	if r.o.Target.TLS {
		scheme = "https"
	}
	req, err := http.NewRequestWithContext(ctx, j.Method, scheme+"://"+r.o.Target.Addr()+j.Path, bytes.NewReader(body))
	if err != nil {
		r.fail(j.ID, ev, began, http.StatusBadRequest, "That request could not be understood.")
		return
	}
	for k, vs := range ev.ReqHeader {
		for _, v := range vs {
			req.Header.Add(k, v)
		}
	}
	req.Host = r.o.Target.Addr() // what the app expects to see, e.g. localhost:3000

	resp, err := r.local.Do(req)
	if err != nil {
		r.fail(j.ID, ev, began, http.StatusBadGateway,
			fmt.Sprintf("The tunnel is up, but nothing is answering on %s.\nStart your app and reload.", r.o.Target))
		return
	}
	defer resp.Body.Close()

	ev.Status = resp.StatusCode
	ev.Took = time.Since(began)
	ev.RespHeader = resp.Header.Clone()
	r.h.request(ev)

	head := headFrom(resp.Header, resp.StatusCode, r.o.Target.Addr())
	sent := r.upload(ctx, j.ID, head, resp.Body, ev.ID)
	r.h.done(ev.ID, sent, time.Since(began))
}

// fail answers with a plain error page, for when the local app cannot.
func (r *httpRunner) fail(id string, ev Event, began time.Time, status int, message string) {
	ev.Status, ev.Took = status, time.Since(began)
	r.h.request(ev)
	head := headFrom(http.Header{"Content-Type": {"text/plain; charset=utf-8"}}, status, r.o.Target.Addr())
	r.upload(context.Background(), id, head, strings.NewReader(message+"\n"), ev.ID)
	r.h.done(ev.ID, int64(len(message)+1), time.Since(began))
}

type head struct {
	Status  int        `json:"status"`
	Headers [][]string `json:"headers"`
}

func headFrom(h http.Header, status int, localHost string) head {
	out := head{Status: status}
	for k, vs := range h {
		for _, v := range vs {
			out.Headers = append(out.Headers, []string{k, v})
		}
	}
	// Lets the server rewrite redirects that point at the local address.
	out.Headers = append(out.Headers, []string{"x-tunnel-local-host", localHost})
	return out
}

// upload streams a response body to the server in pieces. Small bodies go as
// one piece with the head; large ones are cut up and sent several at a time.
// Anything that has arrived is flushed after a few milliseconds, so server-sent
// events and other streams are not held back waiting for a full piece.
func (r *httpRunner) upload(ctx context.Context, id string, h head, body io.Reader, _ int) int64 {
	pieces := make(chan []byte)
	go func() {
		defer close(pieces)
		buf := make([]byte, 64<<10)
		for {
			n, err := body.Read(buf)
			if n > 0 {
				pieces <- append([]byte(nil), buf[:n]...)
			}
			if err != nil {
				return
			}
		}
	}()

	var (
		wg    sync.WaitGroup
		slots = make(chan struct{}, inFlight)
		seq   int
		total int64
		acc   []byte
		sent0 bool
	)
	flush := func(last bool) {
		piece, n := acc, seq
		acc = nil
		seq++
		total += int64(len(piece))
		var hp *head
		if !sent0 {
			hp, sent0 = &h, true
		}
		slots <- struct{}{}
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() { <-slots }()
			r.post(ctx, id, n, last, hp, piece)
		}()
	}

	var timer <-chan time.Time = time.After(chunkWindow) // the head goes out promptly even if the body is slow
	for {
		select {
		case p, ok := <-pieces:
			if !ok {
				flush(true)
				wg.Wait()
				return total
			}
			acc = append(acc, p...)
			if len(acc) >= chunkSize {
				flush(false)
				timer = nil
			} else if timer == nil {
				timer = time.After(chunkWindow)
			}
		case <-timer:
			timer = nil
			if len(acc) > 0 || !sent0 {
				flush(false)
			}
		case <-ctx.Done():
			return total
		}
	}
}

// post uploads one piece, retrying a couple of times if the network hiccups.
func (r *httpRunner) post(ctx context.Context, id string, seq int, last bool, h *head, data []byte) {
	u := fmt.Sprintf("%s/api/respond/%s?seq=%d", r.base, id, seq)
	if last {
		u += "&last=1"
	}
	var headerB64 string
	if h != nil {
		raw, _ := json.Marshal(h)
		headerB64 = base64.StdEncoding.EncodeToString(raw)
	}
	for attempt := 0; attempt < 3; attempt++ {
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, u, bytes.NewReader(data))
		req.Header.Set("Content-Type", "application/octet-stream")
		if headerB64 != "" {
			req.Header.Set("X-Tunnel-Head", headerB64)
		}
		resp, err := r.api.Do(req)
		if err == nil {
			io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return
			}
		}
		if ctx.Err() != nil {
			return
		}
		time.Sleep(time.Duration(attempt+1) * 150 * time.Millisecond)
	}
}

// place turns Vercel's geo fields into "Lahore, PK" (or just "PK", or "").
func place(city, region, country string) string {
	switch {
	case city != "" && country != "":
		return city + ", " + country
	case region != "" && country != "":
		return region + ", " + country
	default:
		return country
	}
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}
