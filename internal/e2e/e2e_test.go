// Package e2e runs a real relay, a real client and a real local app in one
// process and checks that traffic makes it through.
package e2e

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/humairaambreen/tunnel/internal/client"
	"github.com/humairaambreen/tunnel/internal/relay"
	"github.com/humairaambreen/tunnel/internal/target"
)

const keyA = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
const keyB = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"

func newApp(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/hello", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "hello from "+r.Host+" via "+r.Header.Get("X-Forwarded-Host"))
	})
	mux.HandleFunc("/redir", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/hello", http.StatusFound)
	})
	mux.HandleFunc("/echo", func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		w.Write(b)
	})
	mux.HandleFunc("/big", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(strings.Repeat("x", 5<<20)))
	})
	app := httptest.NewServer(mux)
	t.Cleanup(app.Close)
	return app
}

// start runs a client against the relay and waits until it is connected.
func start(t *testing.T, relayURL, appURL, name, key string) (publicURL string, done chan error) {
	t.Helper()
	tgt, err := target.Parse(appURL)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)

	ready := make(chan string, 1)
	done = make(chan error, 1)
	go func() {
		done <- client.Run(ctx, client.Options{Mode: "ws", Relay: relayURL, Name: name, Key: key, Target: tgt},
			client.Hooks{Ready: func(u string) { ready <- u }})
	}()
	select {
	case u := <-ready:
		return u, done
	case err := <-done:
		t.Fatalf("client stopped before connecting: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("client never connected")
	}
	return "", nil
}

func get(t *testing.T, c *http.Client, url string, hdr ...string) (*http.Response, string) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodGet, url, nil)
	for i := 0; i+1 < len(hdr); i += 2 {
		req.Header.Set(hdr[i], hdr[i+1])
	}
	resp, err := c.Do(req)
	if err != nil {
		t.Fatalf("GET %s: %v", url, err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp, string(b)
}

func TestEndToEnd(t *testing.T) {
	rl := httptest.NewServer(relay.New(relay.Config{}).Handler())
	defer rl.Close()
	app := newApp(t)
	noFollow := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

	publicURL, _ := start(t, rl.URL, app.URL, "love", keyA)
	if want := rl.URL + "/love"; publicURL != want {
		t.Fatalf("public URL = %q, want %q", publicURL, want)
	}

	t.Run("prefix is stripped and Host is the local one", func(t *testing.T) {
		resp, body := get(t, noFollow, rl.URL+"/love/hello")
		if resp.StatusCode != 200 || !strings.HasPrefix(body, "hello from "+strings.TrimPrefix(app.URL, "http://")) {
			t.Fatalf("got %d %q", resp.StatusCode, body)
		}
	})

	t.Run("bare name redirects to trailing slash", func(t *testing.T) {
		resp, _ := get(t, noFollow, rl.URL+"/love")
		if resp.StatusCode != http.StatusPermanentRedirect || resp.Header.Get("Location") != "/love/" {
			t.Fatalf("got %d Location=%q", resp.StatusCode, resp.Header.Get("Location"))
		}
	})

	t.Run("app redirects stay inside the tunnel", func(t *testing.T) {
		resp, _ := get(t, noFollow, rl.URL+"/love/redir")
		if got := resp.Header.Get("Location"); got != "/love/hello" {
			t.Fatalf("Location = %q, want /love/hello", got)
		}
	})

	t.Run("cookie and referer route absolute asset paths", func(t *testing.T) {
		resp, _ := get(t, noFollow, rl.URL+"/hello", "Cookie", "tn=love")
		if resp.StatusCode != 200 {
			t.Fatalf("cookie routing: got %d", resp.StatusCode)
		}
		resp, _ = get(t, noFollow, rl.URL+"/hello", "Referer", rl.URL+"/love/")
		if resp.StatusCode != 200 {
			t.Fatalf("referer routing: got %d", resp.StatusCode)
		}
	})

	t.Run("unknown tunnel is 404", func(t *testing.T) {
		if resp, _ := get(t, noFollow, rl.URL+"/nobody/hello"); resp.StatusCode != 404 {
			t.Fatalf("got %d", resp.StatusCode)
		}
	})

	t.Run("request body and large response survive", func(t *testing.T) {
		resp, err := http.Post(rl.URL+"/love/echo", "text/plain", strings.NewReader("ping"))
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if string(b) != "ping" {
			t.Fatalf("echo = %q", b)
		}
		_, big := get(t, noFollow, rl.URL+"/love/big")
		if len(big) != 5<<20 {
			t.Fatalf("big body = %d bytes", len(big))
		}
	})

	t.Run("someone else cannot take the name", func(t *testing.T) {
		tgt, _ := target.Parse(app.URL)
		err := client.Run(context.Background(), client.Options{Mode: "ws", Relay: rl.URL, Name: "love", Key: keyB, Target: tgt}, client.Hooks{})
		var fatal *client.FatalError
		if !errors.As(err, &fatal) {
			t.Fatalf("got %v, want a FatalError", err)
		}
	})

	t.Run("random name when none is requested", func(t *testing.T) {
		u, _ := start(t, rl.URL, app.URL, "", keyB)
		name := strings.TrimPrefix(u, rl.URL+"/")
		if len(name) != 8 {
			t.Fatalf("random name %q", name)
		}
		if _, body := get(t, noFollow, u+"/hello"); !strings.HasPrefix(body, "hello from") {
			t.Fatalf("body %q", body)
		}
	})

	t.Run("dead local app gives 502", func(t *testing.T) {
		dead := httptest.NewServer(http.NotFoundHandler())
		deadURL := dead.URL
		dead.Close()
		u, _ := start(t, rl.URL, deadURL, "deadapp", keyA)
		if resp, _ := get(t, noFollow, u+"/"); resp.StatusCode != http.StatusBadGateway {
			t.Fatalf("got %d", resp.StatusCode)
		}
	})
}
