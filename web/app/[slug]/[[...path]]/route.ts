import { handleVisitor } from "@/lib/proxy";

export const runtime = "nodejs";
export const dynamic = "force-dynamic";
export const maxDuration = 300;

// Every method goes to the same place: whoever is on the other end of the tunnel decides what it means.
export const GET = handleVisitor;
export const POST = handleVisitor;
export const PUT = handleVisitor;
export const PATCH = handleVisitor;
export const DELETE = handleVisitor;
export const HEAD = handleVisitor;
export const OPTIONS = handleVisitor;
