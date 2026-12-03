import { clientIp, json, ownerOf, publicOrigin } from "@/lib/http";
import { nameProblem, randomName } from "@/lib/names";
import { getStore } from "@/lib/store";

export const runtime = "nodejs";
export const dynamic = "force-dynamic";

/** Claim a name (or get a random one). The CLI also calls this to renew. */
export async function POST(req: Request) {
  const owner = await ownerOf(req);
  if (!owner) return json({ error: "Missing client key." }, 400);

  const store = await getStore();
  if (!(await store.hit(`claim:${clientIp(req)}`, 30, 60))) {
    return json({ error: "Too many attempts. Wait a minute." }, 429);
  }

  const body = (await req.json().catch(() => ({}))) as { name?: string };
  const wanted = (body.name ?? "").trim().toLowerCase();
  if (wanted) {
    const problem = nameProblem(wanted);
    if (problem) return json({ error: problem }, 400);
  }

  for (let attempt = 0; attempt < (wanted ? 1 : 8); attempt++) {
    const name = wanted || randomName();
    const result = await store.claim(name, owner);
    if (result === "ok") return json({ name, url: `${publicOrigin(req)}/${name}` });
    if (result === "limit") {
      return json({ error: "You already hold the maximum number of names. Close one first." }, 429);
    }
  }
  return json({ error: "That name is taken. Pick another." }, 409);
}

/** Give the name back right away instead of waiting for the lease to run out. */
export async function DELETE(req: Request) {
  const owner = await ownerOf(req);
  const name = new URL(req.url).searchParams.get("name") ?? "";
  if (!owner || !name) return json({ error: "Bad request." }, 400);
  await (await getStore()).release(name, owner);
  return json({ ok: true });
}
