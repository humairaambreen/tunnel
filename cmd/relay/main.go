// Command relay is the tunnel server. Run it anywhere that can hold a
// WebSocket open; configuration is by environment variable:
//
//	PORT          port to listen on                      (default 8080)
//	PUBLIC_URL    address people visit, no trailing /    (default: from the request)
//	TRUST_PROXY   1 if running behind Render, Fly, etc.  (default 0)
//	MAX_PER_IP    tunnels one address may hold open      (default 5)
package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/humairaambreen/tunnel/internal/relay"
)

func main() {
	cfg := relay.Config{
		PublicURL:  os.Getenv("PUBLIC_URL"),
		TrustProxy: os.Getenv("TRUST_PROXY") == "1",
		MaxPerIP:   envInt("MAX_PER_IP", 5),
	}
	srv := &http.Server{
		Addr:              ":" + env("PORT", "8080"),
		Handler:           relay.New(cfg).Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		// No read/write timeouts on purpose: tunnels carry long downloads,
		// SSE streams and WebSockets.
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdown)
	}()

	log.Printf("relay listening on %s", srv.Addr)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func envInt(key string, fallback int) int {
	if n, err := strconv.Atoi(os.Getenv(key)); err == nil {
		return n
	}
	return fallback
}
