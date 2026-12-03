import { config } from "@/lib/config";
import { json } from "@/lib/http";

export const dynamic = "force-dynamic";

/**
 * Tells the CLI how to connect. Normally "http", which works on Vercel alone.
 * If RELAY_URL is set, the CLI is pointed at that WebSocket relay instead,
 * which is faster and also carries WebSockets.
 */
export function GET() {
  const relay = config.relayUrl();
  return json(relay ? { mode: "ws", relay } : { mode: "http" });
}
