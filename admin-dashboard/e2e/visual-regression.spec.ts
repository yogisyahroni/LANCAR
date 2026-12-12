import { expect, test, type Page } from '@playwright/test'

const THEME_CASES = [
  { mode: 'light', colorScheme: 'light' },
  { mode: 'dark', colorScheme: 'dark' },
] as const

async function installVisualFixture(page: Page) {
  await page.route('**/*', async (route) => {
    const url = route.request().url()
    if (url.includes('/auth/web/me')) {
      await route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify({
          user: {
            id: 'visual-fixture',
            name: 'Visual Fixture',
            role: 'super_admin',
            permissions: ['experience.read'],
          },
        }),
      })
      return
    }
    if (route.request().resourceType() === 'xhr' || route.request().resourceType() === 'fetch') {
      const path = new URL(url).pathname
      const body = path.endsWith('/admin/dashboard/events')
        ? []
        : path.endsWith('/admin/health')
          ? { components: [] }
          : path.endsWith('/admin/dashboard/stats')
            ? {}
            : path.endsWith('/admin/finance/stats')
              ? { model_breakdown: [] }
              : { data: [] }
      await route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(body) })
      return
    }
    await route.continue()
  })
}

test.describe('Admin visual theme regression @visual', () => {
  for (const themeCase of THEME_CASES) {
    test(`login remains readable in ${themeCase.mode} mode`, async ({ page }) => {
      await page.emulateMedia({ colorScheme: themeCase.colorScheme })
      await page.addInitScript((selectedTheme) => {
        window.localStorage.setItem('lancar-admin-theme', selectedTheme)
      }, themeCase.mode)
      await page.goto('/login', { waitUntil: 'networkidle' })
      await page.waitForTimeout(750)
      await expect(page).toHaveScreenshot(`admin-login-${themeCase.mode}.png`, {
        fullPage: true,
        animations: 'disabled',
      })
    })
  }

  test('empty operational dashboard remains readable in light and dark themes', async ({ page }) => {
    await installVisualFixture(page)
    for (const theme of ['light', 'dark'] as const) {
      await page.addInitScript((selectedTheme) => {
        window.localStorage.setItem('lancar-admin-theme', selectedTheme)
      }, theme)
      await page.goto('/dashboard', { waitUntil: 'networkidle' })
      await expect(page.getByRole('heading', { name: 'System Overview' })).toBeVisible()
      await expect(page).toHaveScreenshot(`admin-dashboard-empty-${theme}.png`, {
        fullPage: true,
        animations: 'disabled',
        mask: [page.locator('.leaflet-container')],
      })
    }
  })
})

// RH-030 AC3: the tariff console needs its own visual baseline. The generic
// fixture above answers `{ data: [] }` to every request, which would capture the
// page in a state an operator never sees — empty inputs rather than live rates.
// This fixture returns the real payload shape so the snapshot records the
// console as it actually renders.
const RIDE_PRICING_PAYLOAD = {
  data: {
    fixture_allowed: true,
    policy: {
      version: 4,
      tariff_includes_app_fee: false,
      commission_floor_rate_bps: 100,
      commission_floor_amount_idr: 1000,
      max_subsidy_per_order_idr: 5000,
      pickup_threshold_m: 1500,
      pickup_incentive_rate_per_km_idr: 1200,
      chain_max_dropoff_to_pickup_m: 3000,
      chain_max_remaining_minutes: 25,
      chain_reservation_ttl_seconds: 180,
      driver_insurance_cost_idr: 500,
      change_reason: 'Penyesuaian tarif akhir tahun',
      commission_rates: { MOTOR: 700, CAR: 1500 },
    },
    tariff_bands: [
      {
        id: 'band-motor-1',
        vehicle_type: 'MOTOR',
        zone_code: 'jakarta',
        min_per_km_idr: 2500,
        max_per_km_idr: 3000,
        min_fare_first_4km_idr_min: 10000,
        min_fare_first_4km_idr_max: 12000,
        effective_from: '2026-12-01T00:00:00.000Z',
        effective_to: null,
        source_ref: 'Kemenhub PM 118/2018',
        verified_by: 'ops_admin',
        verified_at: '2026-12-01T00:00:00.000Z',
        is_fixture: false,
      },
    ],
    promo_budget: {
      period_month: '2026-12',
      budget_idr: 50000000,
      used_idr: 12500000,
      config_version: 4,
    },
    recent_audit: [
      {
        id: 'audit-1',
        entity: 'policy',
        action: 'publish',
        actor_id: 'actor-1',
        reason: 'Penyesuaian tarif akhir tahun',
        new_version: 4,
        created_at: '2026-12-09T08:00:00.000Z',
      },
    ],
  },
}

async function installRidePricingVisualFixture(page: Page) {
  await page.route('**/*', async (route) => {
    const request = route.request()
    const url = new URL(request.url())
    const path = url.pathname

    if (path.endsWith('/auth/web/me')) {
      await route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify({
          user: {
            id: 'visual-fixture',
            name: 'Visual Fixture',
            role: 'super_admin',
            permissions: ['experience.read'],
          },
        }),
      })
      return
    }

    if (path.endsWith('/admin/ride/pricing')) {
      await route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify(RIDE_PRICING_PAYLOAD),
      })
      return
    }

    if (request.resourceType() === 'xhr' || request.resourceType() === 'fetch') {
      const body = path.endsWith('/admin/health')
        ? { components: [] }
        : path.endsWith('/admin/dashboard/events')
          ? []
          : { data: [] }
      await route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(body) })
      return
    }

    await route.continue()
  })
}

test.describe('RH-030 ride pricing visual regression @visual @ride', () => {
  for (const theme of ['light', 'dark'] as const) {
    test(`the tariff console remains readable in ${theme} mode`, async ({ page }) => {
      await installRidePricingVisualFixture(page)
      await page.addInitScript((selectedTheme) => {
        window.localStorage.setItem('lancar-admin-theme', selectedTheme)
      }, theme)
      await page.goto('/ride-pricing', { waitUntil: 'networkidle' })

      // Anchor the capture on real content: a snapshot of a skeleton or an error
      // panel would pin the wrong thing for the next reviewer.
      await expect(page.getByRole('heading', { name: /Tarif & Komisi Ride/i })).toBeVisible()
      await expect(page.getByText('Versi aktif: v4')).toBeVisible()

      await expect(page).toHaveScreenshot(`admin-ride-pricing-${theme}.png`, {
        fullPage: true,
        animations: 'disabled',
      })
    })
  }
})
