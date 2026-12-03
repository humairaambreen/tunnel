// Package link holds the few things the client and the relay must agree on:
// header names, the connect path, and how the multiplexed connection is tuned.
package link

import (
	"io"
	"time"

	"github.com/hashicorp/yamux"
)

const (
	PathConnect = "/_connect"

	HeaderName = "X-Tunnel-Name" // relay -> client: the name you got
	HeaderURL  = "X-Tunnel-Url"  // relay -> client: the public URL
	HeaderHost = "X-Tunnel-Host" // client -> relay: Host header to use for your app

	// MaxMessage caps one WebSocket message. It has to be larger than the
	// biggest mux frame, which is bounded by the stream window below.
	MaxMessage = 8 << 20
)

// MuxConfig is used on both ends. The large stream window matters: a stream
// can only have one window of data in flight per round trip, so with the
// 256 KiB default a 100 ms link tops out near 2.5 MB/s per download.
func MuxConfig() *yamux.Config {
	c := yamux.DefaultConfig()
	c.MaxStreamWindowSize = 4 << 20
	c.AcceptBacklog = 512
	c.KeepAliveInterval = 15 * time.Second
	c.ConnectionWriteTimeout = 20 * time.Second
	c.StreamOpenTimeout = 10 * time.Second
	c.LogOutput = io.Discard
	return c
}
