import Redis from "ioredis";
import { config } from "./config";
import type { Msg } from "./types";
import type { ClaimResult, Consumer, Store, Subscription } from "./store";

// Claim a name or renew it. Returns 1 on success, 0 if someone else holds it
// and has used it recently. A holder that has been idle for too long loses it.
//   KEYS: lease, lastUse     ARGV: owner, leaseSec, now, idleMs
const CLAIM = `
local cur = redis.call('GET', KEYS[1])
if cur == ARGV[1] then
  redis.call('EXPIRE', KEYS[1], ARGV[2])
  if redis.call('EXISTS', KEYS[2]) == 1 then
    redis.call('EXPIRE', KEYS[2], ARGV[2])
  else
    redis.call('SET', KEYS[2], ARGV[3], 'EX', ARGV[2])
  end
  return 1
end
if cur then
  local last = tonumber(redis.call('GET', KEYS[2]) or '0')
  if (tonumber(ARGV[3]) - last) < tonumber(ARGV[4]) then return 0 end
end
redis.call('SET', KEYS[1], ARGV[1], 'EX', ARGV[2])
redis.call('SET', KEYS[2], ARGV[3], 'EX', ARGV[2])
return 1
`;

// Delete a lease only if it still belongs to the caller.
const RELEASE = `
if redis.call('GET', KEYS[1]) == ARGV[1] then
  redis.call('DEL', KEYS[1], KEYS[2])
  return 1
end
return 0
`;

export class RedisStore implements Store {
  private redis: Redis;
  private sub?: Redis;
  private handlers = new Map<string, Set<(msg: string) => void>>();

  constructor(private url: string) {
    this.redis = new Redis(url, { maxRetriesPerRequest: 2, enableReadyCheck: false });
  }

  async claim(name: string, owner: string): Promise<ClaimResult> {
    const now = Date.now();
    const ok = await this.redis.eval(CLAIM, 2, `t:${name}`, `a:${name}`, owner, config.leaseSec(), now, config.idleMs());
    if (ok !== 1) return "taken";

    const key = `o:${owner}`;
    await this.redis.zremrangebyscore(key, "-inf", now);
    const holds = (await this.redis.zscore(key, name)) !== null;
    if (!holds && (await this.redis.zcard(key)) >= config.maxNames()) {
      await this.release(name, owner);
      return "limit";
    }
    const expires = now + config.leaseSec() * 1000;
    await this.redis.zadd(key, expires, name);
    await this.redis.pexpire(key, config.leaseSec() * 1000);
    return "ok";
  }

  async release(name: string, owner: string) {
    await this.redis.eval(RELEASE, 2, `t:${name}`, `a:${name}`, owner);
    await this.redis.zrem(`o:${owner}`, name);
  }

  ownerOf(name: string) {
    return this.redis.get(`t:${name}`);
  }

  async touch(name: string) {
    await this.redis.call("SET", `a:${name}`, String(Date.now()), "XX", "KEEPTTL");
  }

  async enqueue(name: string, job: string) {
    await this.redis.multi().lpush(`q:${name}`, job).expire(`q:${name}`, 60).exec();
  }

  async requeue(name: string, job: string) {
    // Consumers take from the right end, so the right end is the front of the line.
    await this.redis.multi().rpush(`q:${name}`, job).expire(`q:${name}`, 60).exec();
  }

  async attach(name: string, token: string) {
    await this.redis.set(`c:${name}`, token, "EX", 600);
  }

  attached(name: string) {
    return this.redis.get(`c:${name}`);
  }

  consumer(name: string): Consumer {
    // BRPOP blocks its connection, so each open tunnel gets its own.
    const conn = new Redis(this.url, { maxRetriesPerRequest: null, enableReadyCheck: false });
    return {
      next: async (timeoutSec) => {
        const got = await conn.brpop(`q:${name}`, timeoutSec).catch(() => null);
        return got ? got[1] : null;
      },
      close: () => conn.disconnect(),
    };
  }

  async subscribe(channel: string): Promise<Subscription> {
    const sub = this.subscriber();
    const inbox: Msg[] = [];
    let wake: (() => void) | null = null;

    const handler = (raw: string) => {
      inbox.push(JSON.parse(raw) as Msg);
      wake?.();
    };
    const set = this.handlers.get(channel) ?? new Set();
    set.add(handler);
    this.handlers.set(channel, set);
    if (set.size === 1) await sub.subscribe(channel); // resolves once Redis confirms, so nothing is missed

    return {
      next: async (timeoutMs) => {
        if (!inbox.length) {
          await new Promise<void>((resolve) => {
            const timer = setTimeout(resolve, timeoutMs);
            wake = () => {
              clearTimeout(timer);
              resolve();
            };
          });
          wake = null;
        }
        return inbox.shift() ?? null;
      },
      close: () => {
        set.delete(handler);
        if (!set.size) {
          this.handlers.delete(channel);
          void sub.unsubscribe(channel).catch(() => {});
        }
      },
    };
  }

  async publish(channel: string, msg: Msg) {
    await this.redis.publish(channel, JSON.stringify(msg));
  }

  async hit(key: string, limit: number, windowSec: number) {
    const n = await this.redis.incr(`r:${key}`);
    if (n === 1) await this.redis.expire(`r:${key}`, windowSec);
    return n <= limit;
  }

  /** One shared connection per instance listens for every visitor's answer. */
  private subscriber() {
    if (!this.sub) {
      this.sub = new Redis(this.url, { maxRetriesPerRequest: null, enableReadyCheck: false });
      this.sub.on("message", (channel, raw) => {
        for (const handler of this.handlers.get(channel) ?? []) handler(raw);
      });
    }
    return this.sub;
  }
}
