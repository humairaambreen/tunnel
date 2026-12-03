// Command tunnel puts a local port on the internet.
//
//	tunnel 3000                    random URL
//	tunnel 3000 love               your own name, if it is free
//	tunnel http://localhost:3000   a full URL works too
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/humairaambreen/tunnel/internal/client"
	"github.com/humairaambreen/tunnel/internal/names"
	"github.com/humairaambreen/tunnel/internal/target"
)

// version is set at release time with -ldflags "-X main.version=v1.2.3".
var version = "dev"

const usage = `Put a local port on the internet.

Usage:
  tunnel <port|url> [name] [flags]

Examples:
  tunnel 3000                     random URL
  tunnel 3000 love                .../love, if the name is free
  tunnel http://localhost:3000    full URLs work too
  tunnel https://localhost:8443   local HTTPS apps too

Flags:
  -n, --name <name>      same as the positional name
      --server <url>     site to use (default %s, env TUNNEL_SERVER)
      --version          print the version
  -h, --help             show this help

Environment:
  TUNNEL_SERVER, TUNNEL_RELAY, NO_COLOR
`

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	ui := newUI()

	var name, server string
	var showVersion bool
	fs := flag.NewFlagSet("tunnel", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&name, "name", "", "")
	fs.StringVar(&name, "n", "", "")
	fs.StringVar(&server, "server", firstNonEmpty(os.Getenv("TUNNEL_SERVER"), defaultServer), "")
	fs.BoolVar(&showVersion, "version", false, "")

	// Flags may appear before, between or after the positional arguments.
	var pos []string
	for len(args) > 0 {
		if err := fs.Parse(args); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				fmt.Printf(usage, defaultServer)
				return 0
			}
			ui.fail(err)
			return 2
		}
		args = fs.Args()
		if len(args) > 0 {
			pos, args = append(pos, args[0]), args[1:]
		}
	}

	if showVersion || (len(pos) == 1 && pos[0] == "version") {
		fmt.Println("tunnel", version)
		return 0
	}
	if len(pos) == 0 {
		fmt.Fprintf(os.Stderr, usage, defaultServer)
		return 2
	}
	if pos[0] == "help" {
		fmt.Printf(usage, defaultServer)
		return 0
	}
	if len(pos) > 2 {
		ui.fail(errors.New("too many arguments, expected: tunnel <port|url> [name]"))
		return 2
	}
	if len(pos) == 2 {
		if name != "" {
			ui.fail(errors.New("name given twice"))
			return 2
		}
		name = pos[1]
	}

	tgt, err := target.Parse(pos[0])
	if err != nil {
		ui.fail(err)
		return 2
	}
	name = strings.ToLower(name)
	if name != "" {
		if err := names.Validate(name); err != nil {
			ui.fail(err)
			return 2
		}
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	relay, err := findRelay(ctx, server)
	if err != nil {
		ui.fail(err)
		return 1
	}
	key, err := loadKey()
	if err != nil {
		ui.fail(fmt.Errorf("cannot store your key: %w", err))
		return 1
	}

	err = client.Run(ctx, client.Options{Relay: relay, Name: name, Key: key, Target: tgt}, client.Hooks{
		Ready:        func(url string) { ui.ready(url, tgt.String()) },
		Reconnecting: ui.reconnecting,
		Request:      ui.request,
	})
	if err != nil {
		ui.fail(err)
		return 1
	}
	fmt.Fprintln(os.Stderr, "\n  tunnel closed")
	return 0
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}
