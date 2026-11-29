import type { NextConfig } from "next";
import withBundleAnalyzer from '@next/bundle-analyzer';

// The upload origin (api.*) is the only remote host we serve user media from,
// so it is the only host the image optimizer is allowed to fetch.
const mediaOrigin = (() => {
  try {
    return new URL(process.env.NEXT_PUBLIC_API_URL || 'https://api.bawain.my.id');
  } catch {
    return new URL('https://api.bawain.my.id');
  }
})();

const nextConfig: any = {
  output: 'standalone',
  turbopack: {},

  // ─── IMAGE OPTIMIZATION ────────────────────────────────────────────
  // AVIF first (best bytes), WebP fallback. Uploads are already re-encoded
  // to WebP at ingestion; this layer resizes them per device and upgrades
  // to AVIF where the browser accepts it.
  images: {
    // A loopback API origin means a dev/local-docker build, where the Next
    // server process may not be able to reach the API from inside its
    // container. Passthrough there instead of serving 400s for every photo.
    unoptimized: ['localhost', '127.0.0.1', '::1', '0.0.0.0'].includes(mediaOrigin.hostname),
    formats: ['image/avif', 'image/webp'],
    qualities: [75],
    minimumCacheTTL: 86400,
    remotePatterns: [
      {
        protocol: mediaOrigin.protocol.replace(':', ''),
        hostname: mediaOrigin.hostname,
        port: mediaOrigin.port,
        pathname: '/**',
      },
    ],
  },

  // ─── SECURITY HEADERS ──────────────────────────────────────────────
  // These are static headers added by Next.js at the edge/CDN layer.
  // They complement (not replace) the middleware security headers.
  // CSP connect-src MUST include the API origin — the backend is a
  // separate subdomain (api.bawain.my.id) so 'self' alone blocks it.
  async headers() {
    // Build-time: NEXT_PUBLIC_API_URL is available at build time.
    // Extract the origin (e.g. https://api.bawain.my.id) for connect-src.
    const apiOrigin = (() => {
      try {
        const raw = process.env.NEXT_PUBLIC_API_URL || 'https://api.bawain.my.id';
        return new URL(raw).origin;
      } catch {
        return 'https://api.bawain.my.id';
      }
    })();

    return [
      {
        source: '/(.*)',
        headers: [
          {
            key: 'Strict-Transport-Security',
            value: 'max-age=63072000; includeSubDomains; preload',
          },
          {
            key: 'X-Frame-Options',
            value: 'DENY',
          },
          {
            key: 'X-Content-Type-Options',
            value: 'nosniff',
          },
          {
            key: 'Referrer-Policy',
            value: 'strict-origin-when-cross-origin',
          },
          {
            key: 'Permissions-Policy',
            value: 'camera=(), microphone=(), geolocation=(self)',
          },
          {
            key: 'Content-Security-Policy',
            value: [
              "default-src 'self'",
              "script-src 'self' 'unsafe-inline' https://www.googletagmanager.com https://www.google-analytics.com https://static.cloudflareinsights.com",
              "script-src-elem 'self' 'unsafe-inline' https://www.googletagmanager.com https://www.google-analytics.com https://static.cloudflareinsights.com",
              "style-src 'self' 'unsafe-inline'",
              "img-src 'self' data: https: blob:",
              "font-src 'self' data: https:",
              `connect-src 'self' ${apiOrigin} https://nominatim.openstreetmap.org https://www.google-analytics.com https://analytics.google.com https://cloudflareinsights.com wss:`,
              "frame-ancestors 'none'",
              "form-action 'self'",
              "base-uri 'self'",
            ].join('; '),
          },
        ],
      },
      {
        // The worker must never be served stale, or a new deploy cannot ship
        // a new CACHE_VERSION. Placed after `/(.*)` so this value wins.
        source: '/sw.js',
        headers: [
          {
            key: 'Cache-Control',
            value: 'no-cache, no-store, must-revalidate',
          },
        ],
      },
    ];
  },
};

const withAnalyzer = withBundleAnalyzer({
  enabled: process.env.ANALYZE === 'true',
});

export default withAnalyzer(nextConfig);
