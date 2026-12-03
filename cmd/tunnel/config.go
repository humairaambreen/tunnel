package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// defaultServer is the site people install from. Release builds can change
// it with -ldflags "-X main.defaultServer=https://your.site".
var defaultServer = "https://mytunnel.vercel.app"

// route is how the CLI should reach the server, as announced by /api/config.
type route struct {
	Mode  string `json:"mode"` // "http" (Vercel only) or "ws" (a WebSocket relay)
	Relay string `json:"relay"`
}

// discover asks the site how to connect. TUNNEL_RELAY overrides it and forces
// WebSocket mode, which is how you point the CLI at your own relay.
func discover(ctx context.Context, server string) (route, error) {
	if v := os.Getenv("TUNNEL_RELAY"); v != "" {
		return route{Mode: "ws", Relay: v}, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(server, "/")+"/api/config", nil)
	if err != nil {
		return route{}, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return route{}, fmt.Errorf("cannot reach %s: %w", server, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return route{}, fmt.Errorf("%s/api/config answered %s", server, resp.Status)
	}
	var r route
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil || (r.Mode != "http" && r.Mode != "ws") {
		return route{}, errors.New("that server does not look like a tunnel server")
	}
	return r, nil
}

// loadKey returns this machine's private key, creating it on first use.
// The relay only ever sees its hash; it is what lets you get the same name
// back after a reconnect while nobody else can take it.
func loadKey() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	path := filepath.Join(dir, "tunnel", "key")

	if b, err := os.ReadFile(path); err == nil && len(strings.TrimSpace(string(b))) >= 32 {
		return strings.TrimSpace(string(b)), nil
	}

	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	key := hex.EncodeToString(raw)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return "", err
	}
	if err := os.WriteFile(path, []byte(key+"\n"), 0o600); err != nil {
		return "", err
	}
	return key, nil
}
