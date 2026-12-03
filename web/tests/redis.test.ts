import { afterEach, describe, expect, it, vi } from "vitest";

// The same behaviour as the in-memory store, but through the real Redis code
// (including the Lua scripts), against an in-process Redis.
// The mock has no BRPOP, so a shim polls RPOP, which is what the real command does without the waiting.
vi.mock("ioredis", async () => {
  const Mock = (await import("ioredis-mock")).default;
  return {
    default: class extends Mock {
      async brpop(key: string, timeout: number) {
        const end = Date.now() + timeout * 1000;
        for (;;) {
          const value = await this.rpop(key);
          if (value) return [key, value];
          if (Date.now() >= end) return null;
          await new Promise((r) => setTimeout(r, 5));
        }
      }
    },
  };
});

import { RedisStore } from "@/lib/store-redis";

afterEach(() => {
  delete process.env.TUNNEL_IDLE_MS;
  delete process.env.TUNNEL_MAX_NAMES;
});

// The mock shares one database between instances, so every test gets names of its own.
let n = 0;
const unique = (name: string) => `${name}${++n}x${Date.now()}`;
const fresh = () => new RedisStore("redis://mock");

describe("RedisStore", () => {
  it("claims, renews and refuses strangers", async () => {
    const s = fresh();
    const alice = unique("alice"), bob = unique("bob"), love = unique("love"), one = unique("one"), two = unique("two"), three = unique("three");
    expect(await s.claim(love, alice)).toBe("ok");
    expect(await s.claim(love, alice)).toBe("ok");
    expect(await s.claim(love, bob)).toBe("taken");
    expect(await s.ownerOf(love)).toBe(alice);
  });

  it("releases only for the owner", async () => {
    const s = fresh();
    const alice = unique("alice"), bob = unique("bob"), love = unique("love"), one = unique("one"), two = unique("two"), three = unique("three");
    await s.claim(love, alice);
    await s.release(love, bob);
    expect(await s.ownerOf(love)).toBe(alice);
    await s.release(love, alice);
    expect(await s.ownerOf(love)).toBeNull();
    expect(await s.claim(love, bob)).toBe("ok");
  });

  it("reclaims a name that went unused", async () => {
    process.env.TUNNEL_IDLE_MS = "30";
    const s = fresh();
    const alice = unique("alice"), bob = unique("bob"), love = unique("love"), one = unique("one"), two = unique("two"), three = unique("three");
    await s.claim(love, alice);
    expect(await s.claim(love, bob)).toBe("taken");
    await new Promise((r) => setTimeout(r, 50));
    expect(await s.claim(love, bob)).toBe("ok");
  });

  it("limits names per person", async () => {
    process.env.TUNNEL_MAX_NAMES = "2";
    const s = fresh();
    const alice = unique("alice"), bob = unique("bob"), love = unique("love"), one = unique("one"), two = unique("two"), three = unique("three");
    expect(await s.claim(one, alice)).toBe("ok");
    expect(await s.claim(two, alice)).toBe("ok");
    expect(await s.claim(three, alice)).toBe("limit");
    expect(await s.ownerOf(three)).toBeNull(); // the refused claim was undone
  });

  it("delivers jobs through the queue and answers through pub/sub", async () => {
    const s = fresh();
    const alice = unique("alice"), bob = unique("bob"), love = unique("love"), one = unique("one"), two = unique("two"), three = unique("three");
    const consumer = s.consumer(love);
    const sub = await s.subscribe("r:abc");

    await s.enqueue(love, "job-1");
    expect(await consumer.next(1)).toBe("job-1");

    await s.publish("r:abc", { seq: 0, last: true, data: "aGk=" });
    expect(await sub.next(500)).toEqual({ seq: 0, last: true, data: "aGk=" });
    expect(await sub.next(30)).toBeNull();

    sub.close();
    consumer.close();
  });

  it("counts hits against a limit", async () => {
    const s = fresh();
    const alice = unique("alice"), bob = unique("bob"), love = unique("love"), one = unique("one"), two = unique("two"), three = unique("three");
    const results = [];
    for (let i = 0; i < 4; i++) results.push(await s.hit("k", 3, 60));
    expect(results).toEqual([true, true, true, false]);
  });
});
