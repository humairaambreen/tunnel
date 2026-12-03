import { config } from "./config";
import { clientIp, fromBase64, isHopByHop, randomId, text, toBase64 } from "./http";
import { nameProblem } from "./names";
import { Ordered } from "./ordered";
import { getStore } from "./store";
import type { Job } from "./types";

const COOKIE = "tn";

/** Splits "/love/a/b" into ["love", "/a/b"]; "/love" gives ["love", "/"]. */
export function splitFirst(path: string): [string, string] {
  const trimmed = path.replace(/^\/+/, "");
  const at = trimmed.indexOf("/");
  return at < 0 ? [trimmed, "/"] : [trimmed.slice(0, at), trimmed.slice(at)];
}

interface Route {
  name: string;
  /** "/love" when the URL started with the name, "" when found by cookie or referer. */
  prefix: string;
  /** What the local app should see as the path. */
  path: string;
}

/**
 * Works out which tunnel a request is for, in this order:
 *   1. /name/...      the normal case; the name is stripped before forwarding
 *   2. cookie "tn"    so an app's absolute links like /static/app.js keep working
 *   3. Referer path   the same, for the very first sub-request before the cookie lands
 */
async function route(req: Request, url: URL): Promise<Route | null> {
  const store = await getStore();
  const [first, rest] = splitFirst(url.pathname);

  if (!nameProblem(first) && (await store.ownerOf(first))) {
    return { name: first, prefix: "/" + first, path: rest };
  }

  const cookie = req.headers.get("cookie")?.match(new RegExp(`(?:^|; )${COOKIE}=([a-z0-9-]+)`))?.[1];
  if (cookie && (await store.ownerOf(cookie))) return { name: cookie, prefix: "", path: url.pathname };

  const referer = req.headers.get("referer");
  if (referer) {
    try {
      const ref = new URL(referer);
      const [refName] = splitFirst(ref.pathname);
      if (ref.host === url.host && !nameProblem(refName) && (await store.ownerOf(refName))) {
        return { name: refName, prefix: "", path: url.pathname };
      }
    } catch {
      /* ignore a malformed referer */
    }
  }
  return null;
}

/** Keeps an app's redirects inside the tunnel: "/login" becomes "/love/login". */
function fixLocation(location: string, prefix: string, localHost: string | null): string {
  if (!prefix) return location;
  if (location.startsWith("/") && !location.startsWith("//")) return prefix + location;
  try {
    const u = new URL(location);
    if (localHost && u.host === localHost) return prefix + u.pathname + u.search + u.hash;
  } catch {
    /* a relative location like "next" is already fine */
  }
  return location;
}

/** Handle one visitor request: queue it for the CLI and stream the answer back. */
export async function handleVisitor(req: Request): Promise<Response> {
  const url = new URL(req.url);
  const found = await route(req, url);
  if (!found) {
    return text404(url.pathname === "/" ? "This is a tunnel server." : "No tunnel here. It may be offline, or the name is wrong.");
  }

  const length = Number(req.headers.get("content-length") ?? 0);
  if (length > config.maxBody()) return text("That request body is too large for this tunnel.", 413);
  const body = req.body ? new Uint8Array(await req.arrayBuffer()) : new Uint8Array();
  if (body.length > config.maxBody()) return text("That request body is too large for this tunnel.", 413);

  const headers: [string, string][] = [];
  req.headers.forEach((value, key) => {
    if (!isHopByHop(key) && key !== "host" && key !== "content-length") headers.push([key, value]);
  });
  headers.push(["x-forwarded-for", [req.headers.get("x-forwarded-for"), clientIp(req)].filter(Boolean).join(", ")]);
  headers.push(["x-forwarded-host", req.headers.get("x-forwarded-host") ?? url.host]);
  headers.push(["x-forwarded-proto", req.headers.get("x-forwarded-proto") ?? url.protocol.replace(":", "")]);

  const store = await getStore();
  const id = randomId();
  const answer = new Ordered(await store.subscribe(`r:${id}`)); // listen before asking, or the reply could be missed

  const job: Job = {
    id,
    method: req.method,
    path: found.path + url.search,
    headers,
    body: body.length ? toBase64(body) : "",
    at: Date.now(),
    from: visitorOf(req),
  };
  await Promise.all([store.enqueue(found.name, JSON.stringify(job)), store.touch(found.name)]);

  const first = await answer.next(config.answerMs());
  if (!first?.head) {
    answer.close();
    return text(
      `The tunnel "${found.name}" did not answer. Its app may not be running, or the CLI may have disconnected.`,
      504,
    );
  }

  const out = new Headers();
  let localHost: string | null = null;
  for (const [key, value] of first.head.headers) {
    const lower = key.toLowerCase();
    if (isHopByHop(lower) || lower === "content-length") continue;
    if (lower === "x-tunnel-local-host") localHost = value; // from the CLI, not the app
    else out.append(key, value);
  }
  const location = out.get("location");
  if (location) out.set("location", fixLocation(location, found.prefix, localHost));
  if (found.prefix && !req.headers.get("cookie")?.includes(`${COOKIE}=${found.name}`)) {
    out.append("set-cookie", `${COOKIE}=${found.name}; Path=/; HttpOnly; SameSite=Lax`);
  }

  const status = first.head.status;
  const empty = req.method === "HEAD" || status === 204 || status === 205 || status === 304;
  if (empty) {
    answer.close();
    return new Response(null, { status, headers: out });
  }

  const stream = new ReadableStream<Uint8Array>({
    async start(controller) {
      if (first.data) controller.enqueue(fromBase64(first.data));
      if (first.last) {
        answer.close();
        controller.close();
      }
    },
    async pull(controller) {
      if (answer.done) return;
      const msg = await answer.next(config.silenceMs());
      if (!msg) {
        answer.close();
        controller.close();
        return;
      }
      if (msg.data) controller.enqueue(fromBase64(msg.data));
      if (msg.last) {
        answer.close();
        controller.close();
      }
    },
    cancel() {
      answer.close();
    },
  });
  return new Response(stream, { status, headers: out });
}

/** Vercel adds these headers on its edge; locally they are simply absent. */
function visitorOf(req: Request): Job["from"] {
  const decode = (v: string | null) => {
    if (!v) return undefined;
    try {
      return decodeURIComponent(v);
    } catch {
      return v;
    }
  };
  return {
    ip: clientIp(req),
    country: decode(req.headers.get("x-vercel-ip-country")),
    region: decode(req.headers.get("x-vercel-ip-country-region")),
    city: decode(req.headers.get("x-vercel-ip-city")),
  };
}

function text404(message: string) {
  return text(message, 404);
}
