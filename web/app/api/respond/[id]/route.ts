import { json, toBase64 } from "@/lib/http";
import { getStore } from "@/lib/store";

export const runtime = "nodejs";
export const dynamic = "force-dynamic";
export const maxDuration = 60;

/**
 * The CLI posts the app's answer here in pieces: ?seq=0, 1, 2 ... with
 * last=1 on the final one. The first piece also carries the status and
 * headers in x-tunnel-head (base64 JSON). Pieces may arrive out of order.
 *
 * The id is 128 random bits known only to this server and the CLI that
 * received the job, so it doubles as the credential.
 */
export async function POST(req: Request, ctx: { params: Promise<{ id: string }> }) {
  const { id } = await ctx.params;
  if (!/^[a-f0-9]{32}$/.test(id)) return json({ error: "Bad id." }, 400);

  const url = new URL(req.url);
  const seq = Number(url.searchParams.get("seq"));
  if (!Number.isInteger(seq) || seq < 0) return json({ error: "Bad seq." }, 400);

  const headB64 = req.headers.get("x-tunnel-head");
  const head = headB64 ? JSON.parse(Buffer.from(headB64, "base64").toString()) : undefined;
  const data = new Uint8Array(await req.arrayBuffer());

  const store = await getStore();
  await store.publish(`r:${id}`, {
    seq,
    last: url.searchParams.get("last") === "1" || undefined,
    head,
    data: data.length ? toBase64(data) : undefined,
  });
  return json({ ok: true });
}
