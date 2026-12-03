const ALPHABET = "abcdefghjkmnpqrstuvwxyz23456789"; // no i, l, o, 0, 1: easy to misread
const VALID = /^[a-z0-9][a-z0-9-]{1,30}[a-z0-9]$/;

// Words that would collide with site routes or look official.
const RESERVED = new Set([
  "admin", "api", "assets", "config", "favicon", "health", "install", "robots",
  "static", "status", "tunnel", "www", "relay", "login", "support",
]);

/** Returns why a name cannot be used, or null if it can. */
export function nameProblem(name: string): string | null {
  if (!VALID.test(name)) {
    return "Use 3 to 32 lowercase letters, digits or dashes, and don't start or end with a dash.";
  }
  if (RESERVED.has(name)) return "That name is reserved.";
  return null;
}

/** A short random name such as "k7m2qx9d". */
export function randomName(length = 8): string {
  const bytes = crypto.getRandomValues(new Uint8Array(length));
  return Array.from(bytes, (b) => ALPHABET[b % ALPHABET.length]).join("");
}
