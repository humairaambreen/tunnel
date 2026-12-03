"use client";

import { useEffect, useState } from "react";
import { CopyButton } from "./CopyButton";

type Platform = "unix" | "win";

/** The one-line install command, for whichever system the visitor is on. */
export function Install() {
  const [platform, setPlatform] = useState<Platform>("unix");
  const [origin, setOrigin] = useState("https://your-site.vercel.app");

  useEffect(() => {
    setOrigin(location.origin);
    if (/win/i.test(navigator.platform)) setPlatform("win");
  }, []);

  const command =
    platform === "win" ? `irm ${origin}/install.ps1 | iex` : `curl -fsSL ${origin}/install.sh | sh`;

  return (
    <div>
      <div className="tabs" role="tablist">
        <button className="tab" role="tab" aria-selected={platform === "unix"} onClick={() => setPlatform("unix")}>
          macOS and Linux
        </button>
        <button className="tab" role="tab" aria-selected={platform === "win"} onClick={() => setPlatform("win")}>
          Windows
        </button>
      </div>
      <div className="command">
        <code>{command}</code>
        <CopyButton text={command} />
      </div>
    </div>
  );
}
