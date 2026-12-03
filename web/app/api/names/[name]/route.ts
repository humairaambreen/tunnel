import { clientIp, json } from "@/lib/http";
import { nameProblem } from "@/lib/names";
import { getStore } from "@/lib/store";

export const runtime = "nodejs";
export const dynamic = "force-dynamic";

/** Powers the name checker on the home page. */
export async function GET(req: Request, ctx: { params: Promise<{ name: string }> }) {
  const name = (await ctx.params).name.toLowerCase();
  const problem = nameProblem(name);
  if (problem) return json({ available: false, reason: problem });

  const store = await getStore();
  if (!(await store.hit(`names:${clientIp(req)}`, 60, 60))) {
    return json({ available: false, reason: "Slow down a little." }, 429);
  }
  const taken = (await store.ownerOf(name)) !== null;
  return json({ available: !taken, reason: taken ? "Someone is using it right now." : null });
}
