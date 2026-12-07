# CDN & Media Pipeline — TEMBUS (PERF-2026-004)

## CDN
- Cloudflare (sudah tunnel) untuk static assets + images.
- Cache-Control headers di frontend/admin (next.config / vite).

## Media Pipeline
- Upload: multer (sudah ada) → sharp (WebP/AVIF) → S3 → CDN.
- Resize variants: thumbnail (200px), medium (800px), original.
- Lazy loading + responsive srcset di frontend.

## Action Items
- [ ] CDN config (Cloudflare page rules / cache rules).
- [ ] sharp integration di upload pipeline.
- [ ] Lazy loading + srcset di frontend/admin.
- [ ] Evidence: Lighthouse score + CDN config.