# tunnel

Give your local app a public link with one command.

```
$ tunnel 3000 love
```

```
  tunnel                                                          ● online  4m

  https://mytunnel.vercel.app/love
  forwarding to http://localhost:3000

  requests 5    errors 1    avg 42ms    in/out 1.2 KB / 38.4 KB

  TIME     METHOD  PATH                      TOOK  FROM
  14:02:11 GET     /                    200   8ms  Lahore, PK
  14:02:14 POST    /api/login           401  21ms  Berlin, DE
  14:02:23 GET     /api/report          500 142ms  Berlin, DE

  ↑↓ select   enter inspect   r replay   c copy link   s phone qr   q quit
```

I wanted something like ngrok that I could host myself for free, that installs with one line on any machine, and that I'd actually enjoy looking at while I work. The whole thing runs on Vercel. There's no server to keep alive.

## Install

macOS, Linux, FreeBSD, Termux:

```sh
curl -fsSL https://mytunnel.vercel.app/install.sh | sh
```

Windows (PowerShell):

```powershell
irm https://mytunnel.vercel.app/install.ps1 | iex
```

The script picks the right build for your system, checks its SHA-256, puts the binary somewhere sensible and fixes your `PATH`. Open a new terminal and you're done.

## Use it

```sh
tunnel 3000                      # random link, like /k7m2qx9d
tunnel 3000 love                 # /love, if it's free
tunnel http://localhost:3000     # full URLs work too
tunnel https://localhost:8443    # so do local HTTPS apps
```

In a terminal you get a small dashboard instead of a wall of logs:

| Key | What it does |
|---|---|
| `↑` `↓` | Pick a request |
| `enter` | Inspect it: headers, a preview of the body, where the visitor is |
| `r` | Replay it against your app. Fix a bug, press one key, see the same request run again |
| `c` | Copy the link |
| `s` | Show a QR code, so you can open the link on your phone |
| `q` | Quit |

Each request shows roughly where the visitor is (city and country), taken from the location headers Vercel adds at its edge. Only you see that, in your own terminal. Add `--plain` for a simple scrolling log, which is also what you get when output isn't a terminal.

### Names don't last forever

A name is a lease, not a purchase:

- It's yours while your tunnel is open. Quit, and it's free immediately.
- If your connection drops, it's held for you for 10 minutes.
- If nobody has visited it for 2 hours, anyone else can take it, even if your tunnel is still open. The CLI also closes itself after `--idle` (2 hours by default) with no visitors, and says so.
- One person can hold 3 names at once.

Your identity is a random key the CLI creates the first time you run it. The server only ever sees a hash of it.

## How it works

```mermaid
flowchart LR
    V([Visitor]) -->|"mytunnel.vercel.app/love/..."| F
    subgraph Vercel
      F["Function<br/>finds the tunnel"]
      C["Function<br/>/api/connect"]
      R["Function<br/>/api/respond"]
    end
    F -->|"queue the request"| DB[("Redis")]
    DB -->|"BRPOP"| C
    C ==>|"one long streaming response"| CLI["tunnel CLI"]
    CLI -->|"HTTP"| App["localhost:3000"]
    CLI -->|"POST the answer in pieces"| R
    R -->|"publish"| DB
    DB -->|"subscribe"| F
```

Vercel functions are short-lived and can't accept WebSocket connections, so there's no socket to keep open. Instead:

1. The CLI opens one request, `/api/connect`, and the server keeps streaming it. Each visitor's request arrives as a line of JSON. After about five minutes the server ends the stream and the CLI reconnects straight away.
2. A visitor's request lands on a function, which puts it in a Redis queue and listens for the answer.
3. The CLI runs the request against your app and posts the response back in pieces. Several pieces go up at once, so big downloads aren't limited by one round trip each, and anything that has arrived is sent within a few milliseconds, so server-sent events keep flowing.
4. The function hands the pieces to the visitor in order, as they arrive.

Redis is how functions on different machines talk to each other. Requests sit in it for under a minute and aren't kept.

### Idle mode

When nobody has visited for ten minutes, the CLI asks the server to wait longer between database checks. That keeps a quiet tunnel cheap. It doesn't slow the next visitor down: the server's wait ends the moment a request arrives.

### The fast mode

If you can host a small always-on server, there's an optional second route. The Go relay in `cmd/relay` carries everything over one multiplexed WebSocket: no Redis, lower latency, and WebSockets (hot reload, live apps) pass through. Run it anywhere that supports WebSockets and set `RELAY_URL` on the Vercel project. The CLI is told about it automatically and switches over. If you don't set it, nothing changes.

## Host your own

You need a Vercel account and a Redis database. Both have free tiers.

1. **Import the repo into Vercel** and set the **Root Directory** to `web`.
2. **Add a Redis database** from the Vercel Marketplace (Upstash has a free plan). The integration adds a `REDIS_URL` environment variable to the project. Any Redis that accepts normal connections works.
3. **Deploy.** Optionally set `PUBLIC_URL` if you use a custom domain.
4. **Point the CLI at your site.** The default address is in `cmd/tunnel/config.go` (`defaultServer`), and the install scripts in `web/public` take a `TUNNEL_REPO`. Then tag a release so the installers have something to download:

```sh
git tag v0.1.0 && git push --tags
```

| Variable | Meaning |
|---|---|
| `REDIS_URL` | Required. Where the functions share state. |
| `PUBLIC_URL` | The address people visit, if it isn't the one Vercel serves. |
| `RELAY_URL` | Optional. A WebSocket relay to use instead of the Vercel route. |
| `TUNNEL_IDLE_MS` | How long an unused name is protected. Default 2 hours. |
| `TUNNEL_MAX_NAMES` | Names one person may hold. Default 3. |

## What to know before you rely on it

Being straight about the limits of running on Vercel:

- **No WebSockets in the Vercel route.** Plain requests, uploads, downloads, streaming and server-sent events all work. A page that needs a WebSocket (a dev server's hot reload, for example) will load but won't live-update. The relay fixes that.
- **Request bodies up to about 3 MB.** Vercel itself stops at 4.5 MB. Responses can be any size, since they stream.
- **A visitor waits at most about 25 seconds** for your app to start answering.
- **It isn't the lowest-latency option.** Every request crosses Vercel and Redis on the way in and out. The relay route is faster. I haven't benchmarked this against ngrok or Cloudflare Tunnel, and they have far bigger networks, so I won't claim it beats them.
- **Free tiers have limits.** A tunnel holds a function open and polls the database, so a tunnel left open all day uses real quota. Check your Vercel and Redis usage before leaving one running around the clock. The idle timeout helps.
- **Abuse is on you.** Anyone can host anything on a public tunnel. The server rate-limits claims and caps names per person, but if you open this to strangers you're responsible for what goes through it. Consider an interstitial page or a login before you do.
- **Visitor addresses.** The app behind the tunnel gets the visitor's address in `X-Forwarded-For`, as with any proxy.

## Develop

```sh
cd web && npm install && npm run dev     # the site and the API, with an in-memory store
go build -o dist/tunnel ./cmd/tunnel
TUNNEL_SERVER=http://localhost:3000 ./dist/tunnel 8080 hello --plain
```

Without `REDIS_URL` the server keeps everything in memory, which works for one local process and nothing else. In production it refuses to start without Redis.

```sh
go test ./...                  # CLI, relay and an end-to-end WebSocket run
cd web && npm test             # name leases, the visitor round trip, and the Redis code against an in-process Redis
```

```
web/                 the site and the API (Next.js on Vercel)
  app/api/           claim, connect, respond, names, config
  app/[slug]/        the route visitors hit
  lib/               store (Redis and in-memory), routing, name rules
  components/        the home page
  public/            install.sh and install.ps1
cmd/tunnel/          the CLI and its dashboard
cmd/relay/           the optional WebSocket relay
internal/client/     both transports, request inspector, replay
internal/relay/      relay internals
```

## License

GPL-3.0. See [LICENSE](LICENSE).
