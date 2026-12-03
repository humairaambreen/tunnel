import type { NextConfig } from "next";

const config: NextConfig = {
  poweredByHeader: false,
  // Tunnel URLs like /love and /love/ are the same thing.
  skipTrailingSlashRedirect: true,
};

export default config;
