import type { NextConfig } from "next";

// Static export: `next build` writes plain files to out/, served by nginx (see README.md).
const config: NextConfig = {
  output: "export",
  reactStrictMode: true,
  poweredByHeader: false,
  images: { unoptimized: true },
};

export default config;
