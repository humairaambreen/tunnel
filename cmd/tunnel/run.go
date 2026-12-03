package main

import (
	"context"
	"fmt"
	"os"
	"sync/atomic"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/humairaambreen/tunnel/internal/client"
	"github.com/humairaambreen/tunnel/internal/target"
)

// runTUI shows the interactive dashboard and returns the process exit code.
func runTUI(ctx context.Context, cancel context.CancelFunc, o client.Options, idle time.Duration) int {
	m := newModel(ctx, o.Target, idle)
	p := tea.NewProgram(m, tea.WithAltScreen(), tea.WithContext(ctx))

	finished := make(chan error, 1)
	go func() {
		err := client.Run(ctx, o, client.Hooks{
			Ready:        func(u string) { p.Send(readyMsg(u)) },
			Reconnecting: func(err error, wait time.Duration) { p.Send(retryMsg{err, wait}) },
			Request:      func(e client.Event) { p.Send(reqMsg(e)) },
			Done:         func(id int, out int64, _ time.Duration) { p.Send(doneMsg{id, out}) },
		})
		finished <- err
		p.Send(endedMsg{err})
	}()

	final, err := p.Run()
	cancel() // stop the client; it gives the name back on its way out
	select {
	case runErr := <-finished:
		if runErr != nil {
			fail(runErr)
			return 1
		}
	case <-time.After(4 * time.Second):
	}
	if err != nil && ctx.Err() == nil {
		fail(err)
		return 1
	}
	if fm, ok := final.(model); ok && fm.idleClosed {
		fmt.Fprintf(os.Stderr, "tunnel closed after %s with no visitors, so the name is free again\n", short(fm.idleLimit))
	}
	return 0
}

// runPlain prints a scrolling log instead of the dashboard.
func runPlain(ctx context.Context, o client.Options, tgt target.Target, idle time.Duration) int {
	p := newPlain()
	idleCtx, stopIdle := context.WithCancel(ctx)
	defer stopIdle()

	var last atomic.Int64
	last.Store(time.Now().UnixNano())
	if idle > 0 {
		go func() {
			for idleCtx.Err() == nil {
				time.Sleep(time.Second)
				if time.Since(time.Unix(0, last.Load())) > idle {
					fmt.Fprintf(os.Stderr, "tunnel closed after %s with no visitors\n", short(idle))
					stopIdle()
				}
			}
		}()
	}
	err := client.Run(idleCtx, o, client.Hooks{
		Ready:        func(u string) { p.ready(u, tgt.String()) },
		Reconnecting: p.reconnecting,
		Request:      func(e client.Event) { last.Store(time.Now().UnixNano()); p.request(e) },
	})
	if err != nil {
		fail(err)
		return 1
	}
	return 0
}
