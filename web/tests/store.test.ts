import { afterEach, describe, expect, it } from "vitest";
import { nameProblem, randomName } from "@/lib/names";
import { MemoryStore } from "@/lib/store-memory";

afterEach(() => {
  delete process.env.TUNNEL_IDLE_MS;
  delete process.env.TUNNEL_MAX_NAMES;
});

describe("names", () => {
  it("accepts normal names and rejects bad or reserved ones", () => {
    for (const ok of ["love", "my-app", "a1b", randomName()]) expect(nameProblem(ok)).toBeNull();
    for (const bad of ["", "ab", "-abc", "abc-", "Love", "a b", "a/b", "api", "admin"]) {
      expect(nameProblem(bad)).not.toBeNull();
    }
  });
});

describe("name leases", () => {
  it("lets the owner renew and keeps strangers out", async () => {
    const store = new MemoryStore();
    expect(await store.claim("love", "alice")).toBe("ok");
    expect(await store.claim("love", "alice")).toBe("ok");
    expect(await store.claim("love", "bob")).toBe("taken");
  });

  it("frees a name when its owner releases it", async () => {
    const store = new MemoryStore();
    await store.claim("love", "alice");
    await store.release("love", "bob"); // not the owner: nothing happens
    expect(await store.ownerOf("love")).toBe("alice");
    await store.release("love", "alice");
    expect(await store.claim("love", "bob")).toBe("ok");
  });

  it("lets someone take a name that has gone unused, even if its owner is still connected", async () => {
    process.env.TUNNEL_IDLE_MS = "30";
    const store = new MemoryStore();
    await store.claim("love", "alice");
    expect(await store.claim("love", "bob")).toBe("taken");
    await new Promise((r) => setTimeout(r, 50));
    expect(await store.claim("love", "bob")).toBe("ok");
    expect(await store.claim("love", "alice")).toBe("taken"); // alice has been replaced
  });

  it("keeps a name that visitors are still using", async () => {
    process.env.TUNNEL_IDLE_MS = "60";
    const store = new MemoryStore();
    await store.claim("love", "alice");
    await new Promise((r) => setTimeout(r, 40));
    await store.touch("love");
    await new Promise((r) => setTimeout(r, 40));
    expect(await store.claim("love", "bob")).toBe("taken");
  });

  it("stops one person from hoarding names", async () => {
    process.env.TUNNEL_MAX_NAMES = "2";
    const store = new MemoryStore();
    expect(await store.claim("one", "alice")).toBe("ok");
    expect(await store.claim("two", "alice")).toBe("ok");
    expect(await store.claim("three", "alice")).toBe("limit");
    expect(await store.claim("two", "alice")).toBe("ok"); // renewing is fine
    await store.release("one", "alice");
    expect(await store.claim("three", "alice")).toBe("ok");
  });
});

describe("rate limit", () => {
  it("allows the limit and then refuses", async () => {
    const store = new MemoryStore();
    const results = await Promise.all([1, 2, 3, 4].map(() => store.hit("k", 3, 60)));
    expect(results).toEqual([true, true, true, false]);
  });
});
