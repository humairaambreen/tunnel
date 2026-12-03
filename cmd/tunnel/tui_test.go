package main

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/humairaambreen/tunnel/internal/client"
	"github.com/humairaambreen/tunnel/internal/target"
)

func sample() model {
	tgt, _ := target.Parse("3000")
	var m tea.Model = newModel(context.Background(), tgt, 0)
	m, _ = m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	m, _ = m.Update(readyMsg("https://mytunnel.vercel.app/love"))
	now := time.Now()
	rows := []client.Event{
		{ID: 1, Time: now, Method: "GET", Path: "/", Status: 200, Took: 8 * time.Millisecond, Visitor: "Lahore, PK", IP: "203.0.113.7",
			ReqHeader: http.Header{"Accept": {"text/html"}, "User-Agent": {"Mozilla/5.0"}}, RespHeader: http.Header{"Content-Type": {"text/html"}}, RespBody: []byte("<h1>hello</h1>")},
		{ID: 2, Time: now, Method: "GET", Path: "/static/app.js", Status: 200, Took: 3 * time.Millisecond, Visitor: "Lahore, PK"},
		{ID: 3, Time: now, Method: "POST", Path: "/api/login", Status: 401, Took: 21 * time.Millisecond, Visitor: "Berlin, DE"},
		{ID: 4, Time: now, Method: "GET", Path: "/api/users?page=2&limit=50", Status: 500, Took: 142 * time.Millisecond, Visitor: "São Paulo, BR"},
	}
	for _, e := range rows {
		m, _ = m.Update(reqMsg(e))
		m, _ = m.Update(doneMsg{id: e.ID, out: 2048})
	}
	return m.(model)
}

func TestTableView(t *testing.T) {
	out := sample().View()
	t.Log("\n" + out)
	for _, want := range []string{"mytunnel.vercel.app/love", "Lahore, PK", "/api/login", "Berlin, DE", "requests", "errors"} {
		if !strings.Contains(out, want) {
			t.Errorf("view is missing %q", want)
		}
	}
}

func TestInspectAndQR(t *testing.T) {
	var m tea.Model = sample()
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyUp})
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyUp})
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyUp})
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if out := m.View(); !strings.Contains(out, "Request") || !strings.Contains(out, "203.0.113.7") {
		t.Errorf("inspector missing detail:\n%s", out)
	}
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'s'}})
	if out := m.View(); !strings.Contains(out, "Scan to open") {
		t.Errorf("qr screen missing:\n%s", out)
	}
}

func TestIdleExit(t *testing.T) {
	tgt, _ := target.Parse("3000")
	m := newModel(context.Background(), tgt, time.Nanosecond)
	time.Sleep(time.Millisecond)
	_, cmd := m.Update(tickMsg(time.Now()))
	if cmd == nil {
		t.Fatal("expected the idle limit to quit the program")
	}
}
