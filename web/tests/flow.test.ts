import { describe, expect, it } from "vitest";
import { POST as claim } from "@/app/api/claim/route";
import { GET as connect } from "@/app/api/connect/route";
import { POST as respond } from "@/app/api/respond/[id]/route";
import { GET as nameCheck } from "@/app/api/names/[name]/route";
import { handleVisitor } from "@/lib/proxy";
import type { Job } from "@/lib/types";

const KEY = "k".repeat(64);
const auth = { authorization: `Bearer ${KEY}` };
const ORIGIN = "https://tunnel.test";

async function claimName(name?: string, key = KEY) {
  return claim(
    new Request(`${ORIGIN}/api/claim`, {
      method: "POST",
      headers: { authorization: `Bearer ${key}`, "x-forwarded-for": "1.2.3.4" },
      body: JSON.stringify({ name }),
    }),
  );
}

/** Plays the part of the CLI: reads one job from the stream. */
async function nextJob(name: string): Promise<{ job: Job; stop: () => void }> {
  const abort = new AbortController();
  const res = await connect(new Request(`${ORIGIN}/api/connect?name=${name}`, { headers: auth, signal: abort.signal }));
  const reader = res.body!.getReader();
  const decoder = new TextDecoder();
  let buffer = "";
  for (;;) {
    const { value, done } = await reader.read();
    if (done) throw new Error("stream ended before a job arrived");
    buffer += decoder.decode(value);
    for (const line of buffer.split("\n")) {
      if (line.startsWith("{") && line.includes('"id"')) return { job: JSON.parse(line), stop: () => abort.abort() };
    }
  }
}

function answer(id: string, seq: number, opts: { head?: object; data?: string; last?: boolean }) {
  return respond(
    new Request(`${ORIGIN}/api/respond/${id}?seq=${seq}${opts.last ? "&last=1" : ""}`, {
      method: "POST",
      headers: opts.head ? { "x-tunnel-head": Buffer.from(JSON.stringify(opts.head)).toString("base64") } : {},
      body: opts.data ?? "",
    }),
    { params: Promise.resolve({ id }) },
  );
}

describe("claim", () => {
  it("hands out the requested name once", async () => {
    const first = await claimName("flowtest");
    expect(first.status).toBe(200);
    expect(await first.json()).toEqual({ name: "flowtest", url: `${ORIGIN}/flowtest` });
    expect((await claimName("flowtest", "x".repeat(64))).status).toBe(409);
  });

  it("gives a random name when none is asked for and rejects bad ones", async () => {
    const random = await (await claimName(undefined, "r".repeat(64))).json();
    expect(random.name).toMatch(/^[a-z0-9]{8}$/);
    expect((await claimName("API", "b".repeat(64))).status).toBe(400);
  });

  it("reports availability for the home page checker", async () => {
    const check = async (name: string) =>
      (await nameCheck(new Request(`${ORIGIN}/api/names/${name}`, { headers: { "x-forwarded-for": "9.9.9.9" } }), {
        params: Promise.resolve({ name }),
      })).json();
    expect((await check("flowtest")).available).toBe(false);
    expect((await check("somethingfree")).available).toBe(true);
    expect((await check("api")).available).toBe(false);
  });
});

describe("a visitor's request", () => {
  it("travels to the CLI and the answer streams back in order", async () => {
    await claimName("loop");
    const visitor = handleVisitor(
      new Request(`${ORIGIN}/loop/hello?x=1`, { method: "POST", body: "ping", headers: { "x-forwarded-for": "5.5.5.5", "x-vercel-ip-country": "PK", "x-vercel-ip-city": "S%C3%A3o%20Paulo" } }),
    );
    const { job, stop } = await nextJob("loop");

    expect(job.method).toBe("POST");
    expect(job.path).toBe("/hello?x=1"); // the name is stripped
    expect(Buffer.from(job.body, "base64").toString()).toBe("ping");
    expect(job.from).toMatchObject({ ip: "5.5.5.5", country: "PK", city: "São Paulo" });
    expect(job.headers.find(([k]) => k === "x-forwarded-for")?.[1]).toContain("5.5.5.5");

    // Send the pieces out of order, as the CLI does when it uploads several at once.
    await answer(job.id, 2, { data: "c", last: true });
    await answer(job.id, 1, { data: "b" });
    await answer(job.id, 0, {
      head: { status: 201, headers: [["content-type", "text/plain"], ["x-tunnel-local-host", "localhost:3000"]] },
      data: "a",
    });

    const res = await visitor;
    stop();
    expect(res.status).toBe(201);
    expect(res.headers.get("content-type")).toBe("text/plain");
    expect(res.headers.get("set-cookie")).toContain("tn=loop");
    expect(await res.text()).toBe("abc");
  });

  it("keeps an app's redirects inside the tunnel", async () => {
    const visitor = handleVisitor(new Request(`${ORIGIN}/loop/redir`));
    const { job, stop } = await nextJob("loop");
    await answer(job.id, 0, {
      head: { status: 302, headers: [["location", "/login"], ["x-tunnel-local-host", "localhost:3000"]] },
      last: true,
    });
    const res = await visitor;
    stop();
    expect(res.headers.get("location")).toBe("/loop/login");
  });

  it("finds the tunnel by cookie for absolute asset paths", async () => {
    const visitor = handleVisitor(new Request(`${ORIGIN}/static/app.js`, { headers: { cookie: "tn=loop" } }));
    const { job, stop } = await nextJob("loop");
    expect(job.path).toBe("/static/app.js"); // untouched: it is not under /loop
    await answer(job.id, 0, { head: { status: 200, headers: [] }, data: "", last: true });
    expect((await visitor).status).toBe(200);
    stop();
  });

  it("does not lose a request to a connection that was replaced", async () => {
    await claimName("handover");
    // An old connection that is still waiting on the queue (the CLI died without it noticing)...
    const ghost = new AbortController();
    await connect(new Request(`${ORIGIN}/api/connect?name=handover`, { headers: auth, signal: ghost.signal }));
    // ...then the CLI reconnects, which makes the new connection the live one.
    const abort = new AbortController();
    const live = await connect(new Request(`${ORIGIN}/api/connect?name=handover`, { headers: auth, signal: abort.signal }));

    const visitor = handleVisitor(new Request(`${ORIGIN}/handover/x`));

    const reader = live.body!.getReader();
    const decoder = new TextDecoder();
    let buffer = "";
    let job: Job | undefined;
    while (!job) {
      const { value, done } = await reader.read();
      if (done) throw new Error("live connection ended before a job arrived");
      buffer += decoder.decode(value);
      const line = buffer.split("\n").find((l) => l.startsWith("{") && l.includes('"id"'));
      if (line) job = JSON.parse(line);
    }
    expect(job.path).toBe("/x");
    await answer(job.id, 0, { head: { status: 200, headers: [] }, data: "ok", last: true });
    expect(await (await visitor).text()).toBe("ok");
    abort.abort();
  });

  it("says 404 for a tunnel that does not exist and 504 when the CLI never answers", async () => {
    expect((await handleVisitor(new Request(`${ORIGIN}/nobody/x`))).status).toBe(404);

    process.env.TUNNEL_ANSWER_MS = "50";
    await claimName("silent", "s".repeat(64));
    expect((await handleVisitor(new Request(`${ORIGIN}/silent/x`))).status).toBe(504);
    delete process.env.TUNNEL_ANSWER_MS;
  });
});
