package main

import (
	"context"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"

	"github.com/humairaambreen/tunnel/internal/client"
	"github.com/humairaambreen/tunnel/internal/target"
)

// TestSnapshot renders the dashboard for the website's terminal page. It is skipped
// unless TUNNEL_SNAPSHOT names an output file. It runs the real client against a real
// server, sends real requests through the public link, and writes the dashboard's own
// ANSI output, so nothing in the picture is made up.
//
//	TUNNEL_SNAPSHOT=out.ans TUNNEL_SNAPSHOT_SERVER=https://mytunnel.vercel.app \
//	TUNNEL_SNAPSHOT_PORT=3000 go test ./cmd/tunnel -run TestSnapshot
func TestSnapshot(t *testing.T) {
	out := os.Getenv("TUNNEL_SNAPSHOT")
	if out == "" {
		t.Skip("set TUNNEL_SNAPSHOT to render a screenshot")
	}
	server := os.Getenv("TUNNEL_SNAPSHOT_SERVER")
	tgt, _ := target.Parse(os.Getenv("TUNNEL_SNAPSHOT_PORT"))
	key, err := loadKey()
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var (
		mu     sync.Mutex
		events []client.Event
		dones  = map[int]int64{}
		url    string
		ready  = make(chan struct{}, 1)
	)
	go client.Run(ctx, client.Options{Mode: "http", Server: server, Name: "love", Key: key, Target: tgt}, client.Hooks{
		Ready: func(u string) {
			mu.Lock()
			url = u
			mu.Unlock()
			select {
			case ready <- struct{}{}:
			default:
			}
		},
		Request: func(e client.Event) { mu.Lock(); events = append(events, e); mu.Unlock() },
		Done:    func(id int, n int64, _ time.Duration) { mu.Lock(); dones[id] = n; mu.Unlock() },
	})
	select {
	case <-ready:
	case <-time.After(15 * time.Second):
		t.Fatal("tunnel never came up")
	}

	visit := func(method, path, body string) {
		req, _ := http.NewRequest(method, url+path, strings.NewReader(body))
		resp, err := http.DefaultClient.Do(req)
		if err == nil {
			io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
		}
		time.Sleep(700 * time.Millisecond)
	}
	visit("GET", "/", "")
	visit("GET", "/static/app.js", "")
	visit("GET", "/api/users?page=2", "")
	visit("POST", "/api/login", `{"user":"sam"}`)
	visit("GET", "/api/orders/1042", "")
	visit("GET", "/favicon.ico", "")
	visit("GET", "/api/report", "")
	time.Sleep(time.Second)

	lipgloss.SetColorProfile(termenv.TrueColor)
	lipgloss.SetHasDarkBackground(true)

	var m tea.Model = newModel(context.Background(), tgt, 0)
	m, _ = m.Update(tea.WindowSizeMsg{Width: 104, Height: 24})
	mu.Lock()
	m, _ = m.Update(readyMsg(url))
	for _, e := range events {
		m, _ = m.Update(reqMsg(e))
		m, _ = m.Update(doneMsg{id: e.ID, out: dones[e.ID]})
	}
	mu.Unlock()
	version = "v0.1.0"
	final := m.(model)
	final.start = time.Now().Add(-4 * time.Minute)
	if err := os.WriteFile(out, []byte(final.View()), 0o644); err != nil {
		t.Fatal(err)
	}
}
