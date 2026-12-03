import { config } from "./config";
import type { Msg } from "./types";
import type { ClaimResult, Consumer, Store, Subscription } from "./store";

interface Lease {
  owner: string;
  lastUse: number;
  expires: number;
}

type Waiter<T> = (value: T | null) => void;

/** A queue that can be waited on with a timeout. */
class Channel<T> {
  private items: T[] = [];
  private waiters: Waiter<T>[] = [];

  pushFront(item: T) {
    const waiter = this.waiters.shift();
    if (waiter) waiter(item);
    else this.items.unshift(item);
  }

  push(item: T) {
    const waiter = this.waiters.shift();
    if (waiter) waiter(item);
    else this.items.push(item);
  }

  next(timeoutMs: number): Promise<T | null> {
    if (this.items.length) return Promise.resolve(this.items.shift() as T);
    return new Promise((resolve) => {
      const timer = setTimeout(() => {
        this.waiters = this.waiters.filter((w) => w !== done);
        resolve(null);
      }, timeoutMs);
      const done: Waiter<T> = (value) => {
        clearTimeout(timer);
        resolve(value);
      };
      this.waiters.push(done);
    });
  }

  /** Wake everyone waiting with nothing, so a closed consumer does not hang. */
  drain() {
    for (const waiter of this.waiters.splice(0)) waiter(null);
  }
}

export class MemoryStore implements Store {
  private leases = new Map<string, Lease>();
  private owned = new Map<string, Map<string, number>>(); // owner -> name -> expiry
  private queues = new Map<string, Channel<string>>();
  private subs = new Map<string, Set<Channel<Msg>>>();
  private tokens = new Map<string, string>();
  private hits = new Map<string, { n: number; until: number }>();

  async claim(name: string, owner: string): Promise<ClaimResult> {
    const now = Date.now();
    const expires = now + config.leaseSec() * 1000;
    const cur = this.leases.get(name);
    const live = cur && cur.expires > now;

    if (live && cur.owner !== owner && now - cur.lastUse < config.idleMs()) return "taken";

    const mine = this.owned.get(owner) ?? new Map<string, number>();
    for (const [n, until] of mine) if (until <= now) mine.delete(n);
    if (!mine.has(name) && mine.size >= config.maxNames()) return "limit";
    mine.set(name, expires);
    this.owned.set(owner, mine);

    const sameOwner = live && cur.owner === owner;
    this.leases.set(name, { owner, lastUse: sameOwner ? cur.lastUse : now, expires });
    return "ok";
  }

  async release(name: string, owner: string) {
    const cur = this.leases.get(name);
    if (cur?.owner !== owner) return;
    this.leases.delete(name);
    this.owned.get(owner)?.delete(name);
  }

  async ownerOf(name: string) {
    const cur = this.leases.get(name);
    return cur && cur.expires > Date.now() ? cur.owner : null;
  }

  async touch(name: string) {
    const cur = this.leases.get(name);
    if (cur) cur.lastUse = Date.now();
  }

  async enqueue(name: string, job: string) {
    this.queue(name).push(job);
  }

  async requeue(name: string, job: string) {
    this.queue(name).pushFront(job);
  }

  async attach(name: string, token: string) {
    this.tokens.set(name, token);
  }

  async attached(name: string) {
    return this.tokens.get(name) ?? null;
  }

  consumer(name: string): Consumer {
    const queue = this.queue(name);
    let closed = false;
    return {
      next: async (timeoutSec) => (closed ? null : queue.next(timeoutSec * 1000)),
      close: () => {
        closed = true;
        queue.drain();
      },
    };
  }

  async subscribe(channel: string): Promise<Subscription> {
    const inbox = new Channel<Msg>();
    const set = this.subs.get(channel) ?? new Set();
    set.add(inbox);
    this.subs.set(channel, set);
    return {
      next: (timeoutMs) => inbox.next(timeoutMs),
      close: () => {
        set.delete(inbox);
        if (!set.size) this.subs.delete(channel);
      },
    };
  }

  async publish(channel: string, msg: Msg) {
    for (const inbox of this.subs.get(channel) ?? []) inbox.push(msg);
  }

  async hit(key: string, limit: number, windowSec: number) {
    const now = Date.now();
    const cur = this.hits.get(key);
    if (!cur || cur.until <= now) {
      this.hits.set(key, { n: 1, until: now + windowSec * 1000 });
      return true;
    }
    cur.n++;
    return cur.n <= limit;
  }

  private queue(name: string) {
    let q = this.queues.get(name);
    if (!q) this.queues.set(name, (q = new Channel<string>()));
    return q;
  }
}
