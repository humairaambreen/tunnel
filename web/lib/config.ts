// Every tunable in one place. Read at call time so tests can change them.

const num = (name: string, fallback: number) => {
  const n = Number(process.env[name]);
  return Number.isFinite(n) && n > 0 ? n : fallback;
};

export const config = {
  /** How long a name stays reserved without its owner checking in. */
  leaseSec: () => num("TUNNEL_LEASE_SEC", 600),
  /** A name nobody has used for this long can be taken, even if its owner is still connected. */
  idleMs: () => num("TUNNEL_IDLE_MS", 2 * 60 * 60 * 1000),
  /** Names one person may hold at once. */
  maxNames: () => num("TUNNEL_MAX_NAMES", 3),
  /** Largest request body we accept, in bytes. Vercel itself stops at 4.5 MB. */
  maxBody: () => num("TUNNEL_MAX_BODY", 3_000_000),
  /** How long a visitor waits for the app to start answering. */
  answerMs: () => num("TUNNEL_ANSWER_MS", 25_000),
  /** How long a streaming response may go silent before we close it. */
  silenceMs: () => num("TUNNEL_SILENCE_MS", 60_000),
  /** Public address people visit. Empty means "work it out from the request". */
  publicUrl: () => (process.env.PUBLIC_URL ?? "").replace(/\/+$/, ""),
  /** Set to also offer the faster WebSocket relay to clients. */
  relayUrl: () => process.env.RELAY_URL ?? "",
};
