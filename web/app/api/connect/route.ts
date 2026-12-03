import { json, ownerOf, randomId } from "@/lib/http";
import { getStore } from "@/lib/store";

export const runtime = "nodejs";
export const dynamic = "force-dynamic";
export const maxDuration = 300; // the longest a Hobby function may stream

const SESSION_MS = 280_000; // end a little before the platform cuts us off; the CLI reconnects at once
const PING_MS = 15_000; // keeps proxies from closing a quiet stream
const RENEW_MS = 60_000;

/**
 * The CLI keeps this request open. Each visitor's request arrives on it as
 * one line of JSON; the CLI answers on /api/respond/<id>.
 *
 * ?idle=1 waits longer between checks, which costs the database less when
 * nobody is visiting.
 */
export async function GET(req: Request) {
  const owner = await ownerOf(req);
  const url = new URL(req.url);
  const name = url.searchParams.get("name") ?? "";
  if (!owner || !name) return json({ error: "Bad request." }, 400);

  const store = await getStore();
  if ((await store.claim(name, owner)) !== "ok") return json({ error: "evicted" }, 409);

  // Only the newest connection may deliver jobs. If a CLI dies and comes back, the old
  // function can still be blocked on the queue; without this it would swallow a request.
  const token = randomId();
  await store.attach(name, token);

  const waitSec = url.searchParams.get("idle") === "1" ? 50 : 20;
  const consumer = store.consumer(name);
  const encoder = new TextEncoder();
  const line = (value: unknown) => encoder.encode(JSON.stringify(value) + "\n");

  const stream = new ReadableStream<Uint8Array>({
    async start(controller) {
      const ended = new AbortController();
      req.signal.addEventListener("abort", () => ended.abort());

      const ping = setInterval(() => controller.enqueue(line({ ping: 1 })), PING_MS);
      const stop = Date.now() + SESSION_MS;
      let renewedAt = Date.now();

      try {
        controller.enqueue(line({ ready: 1 }));
        while (!ended.signal.aborted && Date.now() < stop) {
          const job = await consumer.next(waitSec);
          if (ended.signal.aborted) {
            // A job taken after the CLI hung up would be lost: put it back.
            if (job) await store.requeue(name, job);
            break;
          }
          if (job) {
            if ((await store.attached(name)) !== token) {
              await store.requeue(name, job); // not ours to deliver any more: give it to the live connection
              break;
            }
            controller.enqueue(encoder.encode(job + "\n"));
          }

          if (Date.now() - renewedAt > RENEW_MS) {
            renewedAt = Date.now();
            if ((await store.claim(name, owner)) !== "ok") {
              controller.enqueue(line({ evicted: 1 }));
              break;
            }
          }
        }
      } finally {
        clearInterval(ping);
        consumer.close();
        try {
          controller.close();
        } catch {
          /* the client already left */
        }
      }
    },
    cancel() {
      consumer.close();
    },
  });

  return new Response(stream, {
    headers: {
      "content-type": "application/x-ndjson",
      "cache-control": "no-store, no-transform",
      "x-accel-buffering": "no",
    },
  });
}
