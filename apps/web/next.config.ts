import path from "node:path";
import type { NextConfig } from "next";

// Where the Next server reaches the Go API (server components, rewrites).
const apiUrl = process.env.API_INTERNAL_URL ?? "http://localhost:8080";

const nextConfig: NextConfig = {
  output: "standalone",
  // Monorepo: trace files from the repo root so the standalone build includes workspace packages.
  outputFileTracingRoot: path.join(__dirname, "../.."),
  // The API client ships TypeScript source.
  transpilePackages: ["@assessment/api-client"],
  // The browser calls the API on the same origin, so cookies work without CORS.
  async rewrites() {
    return [
      { source: "/api/:path*", destination: `${apiUrl}/api/:path*` },
      { source: "/healthz", destination: `${apiUrl}/healthz` },
    ];
  },
};

export default nextConfig;
