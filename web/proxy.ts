import { NextResponse } from "next/server";
import type { NextRequest } from "next/server";

/**
 * An app behind a tunnel sometimes sends the browser to "/?room=1234", which
 * leaves its "/name" prefix and lands on this site's own home page. The home
 * page never has a query string, so a query plus the tunnel cookie means the
 * visitor was in a tunnel: send them back into it.
 */
export function proxy(req: NextRequest) {
  const name = req.cookies.get("tn")?.value;
  if (name && /^[a-z0-9-]+$/.test(name) && req.nextUrl.search) {
    return NextResponse.redirect(new URL(`/${name}/${req.nextUrl.search}`, req.url));
  }
}

export const config = { matcher: "/" };
