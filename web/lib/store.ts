import type { Msg } from "./types";

export type ClaimResult = "ok" | "taken" | "limit";

/** Pieces of an answer arriving for one visitor. */
export interface Subscription {
  /** The next message, or null if nothing arrived within timeoutMs. */
  next(timeoutMs: number): Promise<Msg | null>;
  close(): void;
}

/** The CLI's end of a tunnel's queue. One per open connection. */
export interface Consumer {
  /** The next queued job, or null after timeoutSec of silence. */
  next(timeoutSec: number): Promise<string | null>;
  close(): void;
}

/**
 * Everything the functions need to share. Vercel runs each request in a
 * different instance, so none of this can live in memory in production.
 */
export interface Store {
  /** Claim a name, or renew it if the owner already holds it. */
  claim(name: string, owner: string): Promise<ClaimResult>;
  /** Give a name up. Does nothing if someone else holds it. */
  release(name: string, owner: string): Promise<void>;
  /** Who holds this name right now, or null if it is free. */
  ownerOf(name: string): Promise<string | null>;
  /** Note that a visitor just used this name. Keeps it from being reclaimed as idle. */
  touch(name: string): Promise<void>;

  enqueue(name: string, job: string): Promise<void>;
  /** Put a job back at the front, for a consumer that took it but should not deliver it. */
  requeue(name: string, job: string): Promise<void>;
  /** Record which connection is the live one for this tunnel. Older connections lose the right to deliver jobs. */
  attach(name: string, token: string): Promise<void>;
  /** The token of the live connection, or null. */
  attached(name: string): Promise<string | null>;
  consumer(name: string): Consumer;

  subscribe(channel: string): Promise<Subscription>;
  publish(channel: string, msg: Msg): Promise<void>;

  /** Counts one hit against key. False once there have been more than limit in windowSec. */
  hit(key: string, limit: number, windowSec: number): Promise<boolean>;
}

const g = globalThis as unknown as { __tunnelStore?: Store };

/**
 * Redis when REDIS_URL is set. Otherwise an in-memory store, which is fine
 * for `next dev` on one machine and useless on Vercel. In production it
 * refuses to start rather than quietly lose tunnels.
 */
export async function getStore(): Promise<Store> {
  if (g.__tunnelStore) return g.__tunnelStore;

  const url = process.env.REDIS_URL ?? process.env.KV_URL;
  if (url) {
    const { RedisStore } = await import("./store-redis");
    g.__tunnelStore = new RedisStore(url);
  } else if (process.env.NODE_ENV === "production") {
    throw new Error("REDIS_URL is not set. Add a Redis database (for example Upstash) to this Vercel project.");
  } else {
    const { MemoryStore } = await import("./store-memory");
    g.__tunnelStore = new MemoryStore();
  }
  return g.__tunnelStore;
}
