# tunnel

Put a port on your laptop on the internet with one command.

```
$ tunnel 3000 love

  tunnel v0.1.0

  Forwarding  https://mytunnel.vercel.app/love  ->  http://localhost:3000
              Ctrl+C to stop

  14:02:11  GET     /                        200  8ms
  14:02:11  GET     /static/app.js           200  3ms
```

I wanted something like ngrok or Cloudflare Tunnel that I could host myself for free, that installs with a single line on any machine, and that doesn't get in the way. This is that. It's one small Go binary for you, one small Go server for the relay, and a static page on Vercel.

## Install

macOS, Linux, FreeBSD, Termux:

```sh
curl -fsSL https://mytunnel.vercel.app/install.sh | sh
```

Windows (PowerShell):

```powershell
irm https://mytunnel.vercel.app/install.ps1 | iex
```

The script picks the right build for your OS and CPU, checks its SHA-256 against the release, drops the binary somewhere sensible, and fixes your `PATH`. Open a new terminal and you're done.

## Use it

```sh
tunnel 3000                      # random address, like /k7m2qx9d
tunnel 3000 love                 # /love, if nobody has it
tunnel http://localhost:3000     # full URLs work as well
tunnel https://localhost:8443    # so do local HTTPS apps
tunnel 8080 -n demo              # the name can be a flag too
```

A few things worth knowing:

- **Names are yours while you use them.** The first time you run `tunnel`, it creates a private key in your config folder. The relay only ever sees a hash of it. If your Wi-Fi drops, you reconnect to the same name automatically. If you quit, the name stays reserved for you for ten minutes, then anyone can take it.
- **Absolute links work.** Your app at `localhost:3000` thinks it lives at `/`, but the tunnel serves it at `/love/`. The relay rewrites redirects, and remembers which tunnel a browser is on (a cookie, plus the `Referer` as a fallback), so `<script src="/static/app.js">` still finds its way home. If you open two tunnels in the same browser, the one you opened most recently wins for those absolute paths.
- **WebSockets, SSE, uploads and big downloads** pass straight through. Nothing is buffered or parsed in the middle.
- **Not running?** Visitors see a plain `502` that says nothing is listening on your port, instead of a hung page.

## How it works

```mermaid
flowchart LR
    V([Visitor]) -->|"https://mytunnel.vercel.app/love/..."| Vercel
    subgraph Vercel
      S["Static site<br/>install.sh, install.ps1, config.json"]
      R["Rewrite: everything else"]
    end
    R -->|HTTP| Relay
    subgraph Relay["Relay (Go, always on)"]
      Reg["Name registry"]
      Px["Reverse proxy"]
    end
    Px <==>|"one WebSocket,<br/>many multiplexed streams"| CLI
    subgraph Laptop["Your machine"]
      CLI["tunnel CLI"] -->|TCP| App["localhost:3000"]
    end
```

Vercel can't hold a WebSocket open (its functions are short-lived), and a tunnel needs a connection that stays up. So the work is split:

| Piece | Where | Job |
|---|---|---|
| Website, installers, `config.json` | Vercel (static) | Front door. Everything that isn't a static file is rewritten to the relay, so people only ever see your Vercel address. |
| Relay | Anything that runs a Docker container or a Go binary | Keeps tunnel connections, routes visitors to them. |
| CLI | Your machine | Connects out to the relay, so no inbound ports and no firewall changes. |

The CLI finds the relay by reading `config.json` from the site, so the one-liner install needs no configuration.

### What happens to one request

```mermaid
sequenceDiagram
    participant B as Browser
    participant V as Vercel
    participant R as Relay
    participant C as tunnel CLI
    participant A as localhost:3000

    C->>R: WebSocket connect, name=love, key
    R-->>C: 101, you are /love
    Note over C,R: one long-lived connection, multiplexed

    B->>V: GET /love/api/users
    V->>R: GET /love/api/users
    R->>R: find tunnel "love", strip the prefix
    R->>C: open stream, send GET /api/users
    C->>A: dial, copy bytes
    A-->>C: 200 OK ...
    C-->>R: bytes back on the same stream
    R-->>V: 200 OK ...
    V-->>B: 200 OK ...
```

### Why it's quick

None of this is exotic. It's mostly about not doing extra work.

1. **One connection, many streams.** Every request is a new stream on a single multiplexed connection ([yamux](https://github.com/hashicorp/yamux)). Opening a stream costs no round trip, so a page with 80 assets doesn't pay 80 handshakes, and a slow download can't block the next request.
2. **Bytes, not messages.** The CLI copies bytes between the stream and your app. It never parses or re-encodes HTTP, which is also why WebSockets and streaming work without special cases. It only peeks at the first line in each direction to print the log.
3. **Big flow-control windows.** A stream can have one window of data in flight per round trip. The default is 256 KiB, which caps a 100 ms link at roughly 2.5 MB/s per download. Windows here are 4 MiB.
4. **No compression, no copies.** WebSocket compression is off (the payload is usually already compressed, and it costs CPU on both ends), and `Accept-Encoding` passes through untouched.
5. **Outbound-only.** One TLS connection from your machine. Nothing to configure.

I don't want to claim it beats ngrok or Cloudflare Tunnel. They have global edge networks, and a single relay in one region can't compete with that on latency for far-away visitors. What this does is keep the overhead on top of your relay's network as small as I know how to make it. On my own machine, with everything on loopback, a request through the whole tunnel adds roughly 1 to 2 ms and a 50 MB download ran at over 150 MB/s, so the software isn't the bottleneck. On the real internet your relay's location and bandwidth decide, so put it near you.

## Host your own

You need two things: the relay, and the Vercel site.

### 1. Relay

The relay is one container. Anything that supports WebSockets works. A free web-service tier is fine for trying it out, though many of them put idle services to sleep, so for something you rely on, a small always-on VM is better.

With Render, the included `render.yaml` is enough: create a new Blueprint from your fork. Or run it anywhere:

```sh
docker build -t tunnel-relay .
docker run -p 8080:8080 -e PUBLIC_URL=https://mytunnel.vercel.app tunnel-relay
```

| Variable | Default | Meaning |
|---|---|---|
| `PORT` | `8080` | Port to listen on |
| `PUBLIC_URL` | from the request | The address people visit, e.g. your Vercel URL. It's what the CLI prints. |
| `TRUST_PROXY` | `0` | Set to `1` when behind a proxy such as Render, so rate limits see the real client address |
| `MAX_PER_IP` | `5` | Tunnels one address may keep open |

### 2. Site on Vercel

Import the repo into Vercel. There's no build step. Before deploying, point it at your relay in two places:

- `vercel.json`: the `destination` of the rewrite
- `public/config.json`: the `relay` address (used by the CLI to connect)

Then set your own site address as the default in the CLI. Releases do this with a linker flag, and the default lives in `cmd/tunnel/config.go`. Anyone can also override it with `TUNNEL_SERVER`.

### 3. Releases

Tag a version and GitHub Actions builds the CLI for Linux, macOS, FreeBSD and Windows on every common CPU, with checksums:

```sh
git tag v0.1.0 && git push --tags
```

The install scripts download from those releases.

## Run it locally

```sh
go run ./cmd/relay                              # terminal 1
TUNNEL_RELAY=http://localhost:8080 go run ./cmd/tunnel 3000 hello   # terminal 2
curl http://localhost:8080/hello/
```

Tests include a full end-to-end run (real relay, real client, real HTTP app):

```sh
go test ./...
```

## Layout

```
cmd/tunnel/        the CLI
cmd/relay/         the relay server
internal/target    "3000" / "http://localhost:3000" -> something to dial
internal/names     name rules and random names
internal/link      what client and relay agree on
internal/client    connect, reconnect, pipe streams to your app
internal/relay     registry, routing, reverse proxy, rate limits
internal/e2e       end-to-end tests
public/            the Vercel site and the install scripts
tools/site.mjs     regenerates public/index.html (needs the anatomy kit, see the file)
```

## Be a good citizen

A public tunnel can host anything, including things you don't want your domain tied to. The relay rate-limits connections and caps tunnels per address, but if you run this publicly you're responsible for what goes through it. Consider adding an interstitial page, abuse reporting, or putting names behind a login before you open it to strangers. Also note Vercel's terms for proxying traffic through your project.

## License

GPL-3.0. See [LICENSE](LICENSE).
