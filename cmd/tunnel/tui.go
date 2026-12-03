package main

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/atotto/clipboard"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	qrcode "github.com/skip2/go-qrcode"

	"github.com/humairaambreen/tunnel/internal/client"
	"github.com/humairaambreen/tunnel/internal/target"
)

const keepEvents = 500

// Messages the client sends into the UI.
type (
	readyMsg string
	retryMsg struct {
		err  error
		wait time.Duration
	}
	reqMsg  client.Event
	doneMsg struct {
		id  int
		out int64
	}
	replayMsg client.Event
	tickMsg   time.Time
	endedMsg  struct{ err error }
)

type screen int

const (
	screenTable screen = iota
	screenInspect
	screenQR
)

var (
	faint   = lipgloss.AdaptiveColor{Light: "#8a8a8e", Dark: "#6e6e72"}
	normal  = lipgloss.AdaptiveColor{Light: "#3a3a3e", Dark: "#c8c8cc"}
	strong  = lipgloss.AdaptiveColor{Light: "#111113", Dark: "#f4f4f5"}
	green   = lipgloss.AdaptiveColor{Light: "#18794e", Dark: "#4ade80"}
	yellow  = lipgloss.AdaptiveColor{Light: "#946800", Dark: "#facc15"}
	red     = lipgloss.AdaptiveColor{Light: "#cd2b31", Dark: "#f87171"}
	blue    = lipgloss.AdaptiveColor{Light: "#0b68cb", Dark: "#60a5fa"}
	selBack = lipgloss.AdaptiveColor{Light: "#ececf0", Dark: "#232327"}
)

func fg(c lipgloss.AdaptiveColor) lipgloss.Style { return lipgloss.NewStyle().Foreground(c) }

type model struct {
	ctx    context.Context
	tgt    target.Target
	url    string
	status string // "connecting", "online", "retrying"
	retry  string

	events []client.Event
	sel    int
	follow bool
	screen screen

	start, last time.Time
	idleLimit   time.Duration
	idleClosed  bool
	endErr      error

	total, errs int
	sumTook     time.Duration
	in, out     int64

	note      string
	noteUntil time.Time
	w, h      int
}

func newModel(ctx context.Context, t target.Target, idle time.Duration) model {
	now := time.Now()
	return model{ctx: ctx, tgt: t, status: "connecting", follow: true, start: now, last: now, idleLimit: idle, w: 80, h: 24}
}

func (m model) Init() tea.Cmd { return tick() }

func tick() tea.Cmd { return tea.Tick(time.Second, func(t time.Time) tea.Msg { return tickMsg(t) }) }

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height

	case readyMsg:
		m.url, m.status = string(msg), "online"

	case retryMsg:
		m.status, m.retry = "retrying", fmt.Sprintf("%v", msg.err)

	case reqMsg:
		ev := client.Event(msg)
		m.last = time.Now()
		m.add(ev)

	case replayMsg:
		m.add(client.Event(msg))

	case doneMsg:
		for i := len(m.events) - 1; i >= 0; i-- {
			if m.events[i].ID == msg.id {
				m.events[i].BytesOut = msg.out
				break
			}
		}
		m.out += msg.out

	case tickMsg:
		if m.idleLimit > 0 && time.Since(m.last) > m.idleLimit {
			m.idleClosed = true
			return m, tea.Quit
		}
		return m, tick()

	case endedMsg:
		m.endErr = msg.err
		return m, tea.Quit

	case tea.KeyMsg:
		return m.key(msg)
	}
	return m, nil
}

func (m *model) add(ev client.Event) {
	m.total++
	m.in += ev.BytesIn
	m.sumTook += ev.Took
	if ev.Status >= 500 || ev.Status == 0 {
		m.errs++
	}
	m.events = append(m.events, ev)
	if len(m.events) > keepEvents {
		m.events = m.events[len(m.events)-keepEvents:]
		m.sel = max(0, m.sel-1)
	}
	if m.follow {
		m.sel = len(m.events) - 1
	}
}

func (m model) key(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch k.String() {
	case "ctrl+c", "q":
		return m, tea.Quit
	case "esc":
		m.screen = screenTable
	case "up", "k":
		m.sel = max(0, m.sel-1)
		m.follow = false
	case "down", "j":
		if m.sel < len(m.events)-1 {
			m.sel++
		}
		m.follow = m.sel == len(m.events)-1
	case "enter":
		if m.screen == screenInspect {
			m.screen = screenTable
		} else if len(m.events) > 0 {
			m.screen = screenInspect
		}
	case "s":
		if m.screen == screenQR {
			m.screen = screenTable
		} else if m.url != "" {
			m.screen = screenQR
		}
	case "c":
		if m.url != "" {
			if err := clipboard.WriteAll(m.url); err != nil {
				m.say("could not reach the clipboard")
			} else {
				m.say("link copied")
			}
		}
	case "r":
		if len(m.events) > 0 && m.events[m.sel].ReqHeader != nil {
			ev := m.events[m.sel]
			ctx, tgt := m.ctx, m.tgt
			m.say("replaying " + ev.Method + " " + ev.Path)
			return m, func() tea.Msg { return replayMsg(client.Replay(ctx, tgt, ev)) }
		}
		m.say("nothing to replay here")
	}
	return m, nil
}

func (m *model) say(s string) {
	m.note, m.noteUntil = s, time.Now().Add(3*time.Second)
}

// ---------------------------------------------------------------- view

func (m model) View() string {
	var b strings.Builder
	b.WriteString(m.header())
	switch m.screen {
	case screenInspect:
		b.WriteString(m.inspector())
	case screenQR:
		b.WriteString(m.qr())
	default:
		b.WriteString(m.table())
	}
	b.WriteString("\n" + m.footer())
	return lipgloss.NewStyle().Padding(1, 2).Render(b.String())
}

func (m model) inner() int { return max(40, m.w-4) }

func (m model) header() string {
	left := lipgloss.NewStyle().Bold(true).Foreground(strong).Render("tunnel") + fg(faint).Render("  "+version)
	right := m.statusText()
	gap := max(1, m.inner()-lipgloss.Width(left)-lipgloss.Width(right))

	link := fg(faint).Render("waiting for the server...")
	if m.url != "" {
		link = lipgloss.NewStyle().Bold(true).Foreground(blue).Render(m.url)
	}
	stats := fmt.Sprintf("%s %s    %s %s    %s %s    %s %s",
		fg(faint).Render("requests"), fg(strong).Render(fmt.Sprint(m.total)),
		fg(faint).Render("errors"), m.errText(),
		fg(faint).Render("avg"), fg(strong).Render(m.avg()),
		fg(faint).Render("in/out"), fg(strong).Render(size(m.in)+" / "+size(m.out)))

	return left + strings.Repeat(" ", gap) + right + "\n\n" +
		link + "\n" +
		fg(faint).Render("forwarding to "+m.tgt.String()) + "\n\n" +
		stats + "\n\n"
}

func (m model) statusText() string {
	switch {
	case m.status == "connecting":
		return fg(yellow).Render("● connecting")
	case m.status == "retrying":
		return fg(yellow).Render("● reconnecting")
	case time.Since(m.last) > 2*time.Minute:
		return fg(faint).Render("● idle " + short(time.Since(m.last)))
	}
	return fg(green).Render("● online") + fg(faint).Render("  "+short(time.Since(m.start)))
}

func (m model) errText() string {
	if m.errs == 0 {
		return fg(strong).Render("0")
	}
	return fg(red).Render(fmt.Sprint(m.errs))
}

func (m model) avg() string {
	if m.total == 0 {
		return "-"
	}
	return (m.sumTook / time.Duration(m.total)).Round(time.Millisecond).String()
}

func (m model) table() string {
	if len(m.events) == 0 {
		msg := "Waiting for visitors. Open the link above."
		if m.status == "retrying" {
			msg = "Trying to reconnect: " + m.retry
		}
		return fg(faint).Render(msg) + "\n"
	}

	showFrom := m.inner() >= 84
	fromW := 0
	if showFrom {
		fromW = 20
	}
	pathW := max(10, m.inner()-8-1-7-1-3-1-7-1-fromW-3)

	var b strings.Builder
	head := fmt.Sprintf("%-8s %-7s %-*s %3s %7s", "TIME", "METHOD", pathW, "PATH", "", "TOOK")
	if showFrom {
		head += " " + "FROM"
	}
	b.WriteString(fg(faint).Render(head) + "\n")

	rows := max(3, m.h-17)
	from := max(0, min(m.sel-rows/2, len(m.events)-rows))
	to := min(len(m.events), from+rows)
	for i := from; i < to; i++ {
		e := m.events[i]
		path := truncate(e.Path, pathW)
		line := fmt.Sprintf("%s %s %s %s %7s",
			fg(faint).Render(e.Time.Format("15:04:05")),
			methodStyle(e.Method, e.Replay),
			fg(normal).Render(fmt.Sprintf("%-*s", pathW, path)),
			statusStyle(e.Status),
			fg(faint).Render(e.Took.Round(time.Millisecond).String()))
		if showFrom {
			line += " " + fg(faint).Render(truncate(e.Visitor, fromW))
		}
		if i == m.sel {
			line = lipgloss.NewStyle().Background(selBack).Render(line)
		}
		b.WriteString(line + "\n")
	}
	return b.String()
}

func methodStyle(method string, replay bool) string {
	label := fmt.Sprintf("%-7s", method)
	if replay {
		return fg(yellow).Render(label)
	}
	return lipgloss.NewStyle().Foreground(strong).Render(label)
}

func statusStyle(status int) string {
	s := fmt.Sprintf("%3d", status)
	switch {
	case status >= 500 || status == 0:
		return fg(red).Render(s)
	case status >= 400:
		return fg(yellow).Render(s)
	case status >= 300:
		return fg(blue).Render(s)
	}
	return fg(green).Render(s)
}

func (m model) inspector() string {
	if len(m.events) == 0 {
		return ""
	}
	e := m.events[m.sel]
	var b strings.Builder
	title := fmt.Sprintf("%s %s", e.Method, e.Path)
	b.WriteString(lipgloss.NewStyle().Bold(true).Foreground(strong).Render(truncate(title, m.inner())) + "\n")
	meta := fmt.Sprintf("%d  %s", e.Status, e.Took.Round(time.Millisecond))
	if e.Visitor != "" {
		meta += "  from " + e.Visitor
	}
	if e.IP != "" {
		meta += "  (" + e.IP + ")"
	}
	b.WriteString(fg(faint).Render(meta) + "\n\n")

	if e.ReqHeader == nil {
		b.WriteString(fg(faint).Render("Headers and bodies are shown when the tunnel runs over HTTP.") + "\n")
		return b.String()
	}
	budget := max(4, (m.h-14)/2)
	b.WriteString(section("Request", e.ReqHeader.Clone(), e.ReqBody, budget, m.inner()))
	b.WriteString("\n" + section("Response", e.RespHeader, e.RespBody, budget, m.inner()))
	return b.String()
}

func section(title string, h map[string][]string, body []byte, lines, width int) string {
	var b strings.Builder
	b.WriteString(fg(strong).Bold(true).Render(title) + "\n")
	keys := make([]string, 0, len(h))
	for k := range h {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	shown := 0
	for _, k := range keys {
		if shown >= lines {
			b.WriteString(fg(faint).Render(fmt.Sprintf("  ... %d more headers", len(keys)-shown)) + "\n")
			break
		}
		b.WriteString("  " + fg(faint).Render(k+": ") + fg(normal).Render(truncate(strings.Join(h[k], ", "), width-len(k)-6)) + "\n")
		shown++
	}
	if len(body) > 0 {
		b.WriteString("  " + fg(faint).Render("body ") + fg(normal).Render(preview(body, width-10)) + "\n")
	}
	return b.String()
}

// preview shows a body as one line of text, or its size if it is not text.
func preview(body []byte, width int) string {
	if !utf8.Valid(body) {
		return fmt.Sprintf("(binary, %s)", size(int64(len(body))))
	}
	one := strings.Join(strings.Fields(string(body)), " ")
	return truncate(one, width)
}

func (m model) qr() string {
	code, err := qrcode.New(m.url, qrcode.Medium)
	if err != nil {
		return fg(red).Render("could not draw a QR code") + "\n"
	}
	return "\n" + code.ToSmallString(false) + "\n" + fg(faint).Render("Scan to open "+m.url) + "\n"
}

func (m model) footer() string {
	if m.note != "" && time.Now().Before(m.noteUntil) {
		return fg(strong).Render(m.note)
	}
	keys := [][2]string{{"↑↓", "select"}, {"enter", "inspect"}, {"r", "replay"}, {"c", "copy link"}, {"s", "phone qr"}, {"q", "quit"}}
	parts := make([]string, len(keys))
	for i, k := range keys {
		parts[i] = fg(normal).Render(k[0]) + " " + fg(faint).Render(k[1])
	}
	return strings.Join(parts, fg(faint).Render("   "))
}

// ---------------------------------------------------------------- helpers

func truncate(s string, n int) string {
	if n <= 0 {
		return ""
	}
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return string(r[:max(0, n-1)]) + "…"
}

func size(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1f KB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d B", n)
}

func short(d time.Duration) string {
	switch {
	case d >= time.Hour:
		return fmt.Sprintf("%dh%02dm", int(d.Hours()), int(d.Minutes())%60)
	case d >= time.Minute:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	}
	return fmt.Sprintf("%ds", int(d.Seconds()))
}
