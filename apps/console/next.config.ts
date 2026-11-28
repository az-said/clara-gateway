import type { NextConfig } from "next";

const gateway = process.env.CLARA_GATEWAY_URL ?? "http://127.0.0.1:8080";

const nextConfig: NextConfig = {
  async rewrites() {
    return [
      { source: "/v1/:path*", destination: `${gateway}/v1/:path*` },
      { source: "/health", destination: `${gateway}/health` },
      {
        source: "/clara.router.v1.RouterService/:rpc",
        destination: `${gateway}/clara.router.v1.RouterService/:rpc`,
      },
    ];
  },
};

export default nextConfig;
