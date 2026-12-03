"use client";

import { useEffect, useState } from "react";
import { CopyButton } from "./CopyButton";

type Verdict = { state: "idle" } | { state: "checking" } | { state: "ok" } | { state: "bad"; reason: string };

/** Asks the real server whether a name is free, so what you see is what you will get. */
export function NameChecker() {
  const [name, setName] = useState("");
  const [host, setHost] = useState("your-site.vercel.app");
  const [verdict, setVerdict] = useState<Verdict>({ state: "idle" });

  useEffect(() => setHost(location.host), []);

  useEffect(() => {
    const wanted = name.trim().toLowerCase();
    if (!wanted) return setVerdict({ state: "idle" });

    setVerdict({ state: "checking" });
    const controller = new AbortController();
    const timer = setTimeout(async () => {
      try {
        const res = await fetch(`/api/names/${encodeURIComponent(wanted)}`, { signal: controller.signal });
        const body = (await res.json()) as { available: boolean; reason: string | null };
        setVerdict(body.available ? { state: "ok" } : { state: "bad", reason: body.reason ?? "Not available." });
      } catch {
        /* aborted by the next keystroke */
      }
    }, 350);

    return () => {
      clearTimeout(timer);
      controller.abort();
    };
  }, [name]);

  const wanted = name.trim().toLowerCase();
  const command = `tunnel 3000 ${wanted}`;

  return (
    <div>
      <label className="field">
        <span className="prefix mono">{host}/</span>
        <input
          value={name}
          onChange={(e) => setName(e.target.value)}
          placeholder="yourname"
          spellCheck={false}
          autoCapitalize="off"
          autoComplete="off"
          aria-label="Name for your link"
        />
      </label>

      <p className="verdict" aria-live="polite">
        {verdict.state === "checking" && <span className="wait">Checking...</span>}
        {verdict.state === "ok" && <span className="ok">Available right now.</span>}
        {verdict.state === "bad" && <span className="bad">{verdict.reason}</span>}
      </p>

      {verdict.state === "ok" && (
        <div className="command">
          <code>{command}</code>
          <CopyButton text={command} />
        </div>
      )}
    </div>
  );
}
