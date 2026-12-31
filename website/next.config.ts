import path from "node:path";
import type { NextConfig } from "next";

const config: NextConfig = {
  output: "export",
  trailingSlash: true,
  images: { unoptimized: true },
  /* Two languages are two root layouts, so the 404 page brings its own document. */
  experimental: { globalNotFound: true },
  turbopack: { root: path.resolve(__dirname) },
};

export default config;
