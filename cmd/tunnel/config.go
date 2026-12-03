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

// siteConfig is the tiny config.json served next to the website. It tells
// the CLI where the WebSocket relay lives, because Vercel itself cannot
// hold WebSocket connections open.
type siteConfig struct {
	Relay string `json:"relay"`
}

// findRelay returns the relay address: TUNNEL_RELAY wins, otherwise it is
// read from <server>/config.json.
func findRelay(ctx context.Context, server string) (string, error) {
	if v := os.Getenv("TUNNEL_RELAY"); v != "" {
		return v, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(server, "/")+"/config.json", nil)
	if err != nil {
		return "", err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("cannot reach %s: %w", server, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("%s/config.json answered %s", server, resp.Status)
	}
	var c siteConfig
	if err := json.NewDecoder(resp.Body).Decode(&c); err != nil || c.Relay == "" {
		return "", errors.New("config.json has no \"relay\" address")
	}
	return c.Relay, nil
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
