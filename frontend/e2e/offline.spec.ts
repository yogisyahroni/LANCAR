import { test, expect } from '@playwright/test';

/**
 * Offline-first checks for PROD-2026-003.
 *
 * Must run against a production build (`next build` + `next start`) because the
 * service worker is only registered when NODE_ENV === 'production'.
 *
 *   BASE_URL=http://localhost:3100 npx playwright test e2e/offline.spec.ts --project=chromium
 */
const ICONS = ['/icons/icon-192.png', '/icons/icon-512.png', '/icons/icon-maskable-512.png'];

test.describe('@offline offline-first portal', () => {
  test('serves the manifest, PWA icons and a non-cacheable service worker', async ({ request }) => {
    const manifest = await request.get('/manifest.webmanifest');
    expect(manifest.status()).toBe(200);
    const body = await manifest.json();
    expect(body.name).toBe('TEMBUS Customer Portal');
    expect(body.display).toBe('standalone');
    expect(body.icons.map((icon: { src: string }) => icon.src)).toEqual(expect.arrayContaining(ICONS));

    for (const icon of ICONS) {
      const response = await request.get(icon);
      expect(response.status(), icon).toBe(200);
      expect(response.headers()['content-type'], icon).toContain('image/png');
    }

    const worker = await request.get('/sw.js');
    expect(worker.status()).toBe(200);
    expect(worker.headers()['cache-control']).toContain('no-cache');
    expect(await worker.text()).toContain("const CACHE_VERSION = 'tembus-v1'");
  });

  test('registers the worker and serves cached pages with no network', async ({ page, context }) => {
    await page.goto('/offline');
    await page.evaluate(() => navigator.serviceWorker.ready);
    await expect
      .poll(() => page.evaluate(() => Boolean(navigator.serviceWorker.controller)), { timeout: 20000 })
      .toBe(true);

    // Warm the runtime page cache while the network is still up.
    await page.goto('/login');
    await expect(page.getByRole('heading', { level: 1 }).first()).toBeVisible();

    await context.setOffline(true);
    expect(await page.evaluate(() => navigator.onLine)).toBe(false);

    // A never-visited route falls back to the precached /offline document.
    await page.goto('/route-that-was-never-visited');
    await expect(page.getByRole('heading', { name: 'Anda sedang offline' })).toBeVisible();

    // A previously visited route is replayed from cache.
    await page.goto('/login');
    await expect(page.getByRole('heading', { level: 1 }).first()).toBeVisible();
  });
});
