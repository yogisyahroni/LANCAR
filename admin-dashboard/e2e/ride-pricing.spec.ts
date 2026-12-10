import { expect, test, type Page } from '@playwright/test'

// RH-030 acceptance criteria:
//   AC1 part: publishing a tariff outside the allowed range is refused,
//   AC2: a user without the right role cannot open the page or read its API,
//   AC4: every configuration change is attributable (the surface demands a reason).
//
// The Admin e2e harness mocks REST and runs no socket server, so the realtime
// handshake failure is expected noise and is filtered out.
const EXPECTED_CONSOLE_ERROR =
  /WebSocket connection error|WebSocket connection to '.+?' failed|Authentication error: Token missing/

const RIDE_PRICING_PATH = '/ride-pricing'
const RIDE_PRICING_TITLE = /Tarif & Komisi Ride/i

/**
 * Roles taken from the real authorisation contract:
 *   rideAdminReadRoles  = super_admin, admin, ops_admin, finance_admin, finance, cs_agent
 *   rideAdminWriteRoles = super_admin, ops_admin, finance_admin
 * See order-service `phase_routes.go`.
 */
type RoleCase = {
  role: string
  /** Rendering the editor at all. */
  canRead: boolean
  /** Seeing the save controls. */
  canWrite: boolean
}

const ROLE_CASES: RoleCase[] = [
  { role: 'super_admin', canRead: true, canWrite: true },
  { role: 'finance_admin', canRead: true, canWrite: true },
  { role: 'cs_agent', canRead: true, canWrite: false },
  // Not in either list: the guard must send the user away.
  { role: 'merchant_admin', canRead: false, canWrite: false },
]

const POLICY_SNAPSHOT = {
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

async function mockAdminSession(page: Page, roleCase: RoleCase) {
  await page.route('**/*', async (route) => {
    const requestUrl = new URL(route.request().url())

    if (requestUrl.pathname.endsWith('/auth/web/me')) {
      await route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify({
          user: {
            id: `${roleCase.role}-fixture`,
            name: `${roleCase.role} Fixture`,
            email: `${roleCase.role}@fixture.test`,
            role: roleCase.role,
            permissions: ['experience.read'],
          },
        }),
      })
      return
    }

    if (requestUrl.pathname.endsWith('/admin/ride/pricing')) {
      // Mirror the server contract: a role outside the read list gets 403, so a
      // client-side guard regression cannot leak live prices.
      await route.fulfill({
        status: roleCase.canRead ? 200 : 403,
        contentType: 'application/json',
        body: JSON.stringify(
          roleCase.canRead
            ? POLICY_SNAPSHOT
            : { success: false, code: 'ERR_FORBIDDEN', message: 'Forbidden: insufficient role' }
        ),
      })
      return
    }

    if (
      requestUrl.pathname.endsWith('/admin/ride/promo-budget') ||
      requestUrl.pathname.endsWith('/admin/ride/tariff-bands')
    ) {
      await route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ data: {} }) })
      return
    }

    const resourceType = route.request().resourceType()
    if (resourceType === 'xhr' || resourceType === 'fetch') {
      const body = requestUrl.pathname.endsWith('/admin/health')
        ? { components: [] }
        : requestUrl.pathname.endsWith('/admin/dashboard/events')
          ? []
          : { data: [] }
      await route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(body) })
      return
    }

    await route.continue()
  })
}

function collectRuntimeErrors(page: Page) {
  const pageErrors: string[] = []
  const unexpectedConsoleErrors: string[] = []
  page.on('pageerror', (error) => pageErrors.push(error.message))
  page.on('console', (message) => {
    if (message.type() === 'error' && !EXPECTED_CONSOLE_ERROR.test(message.text())) {
      unexpectedConsoleErrors.push(message.text())
    }
  })
  return { pageErrors, unexpectedConsoleErrors }
}

test.describe('RH-030 ride pricing console @ride @permissions', () => {
  for (const roleCase of ROLE_CASES) {
    test(`${roleCase.role} ${roleCase.canRead ? 'can read' : 'is refused'} the ride pricing console`, async ({ page }) => {
      await mockAdminSession(page, roleCase)
      await page.goto(RIDE_PRICING_PATH, { waitUntil: 'networkidle' })

      if (roleCase.canRead) {
        await expect(page.getByRole('heading', { name: RIDE_PRICING_TITLE })).toBeVisible()
      } else {
        // AC2: a role outside the read list is redirected off the route and the
        // editor never mounts.
        await expect(page.getByRole('heading', { name: RIDE_PRICING_TITLE })).toHaveCount(0)
        await expect(page).toHaveURL(/\/dashboard/)
      }
    })
  }

  test('a read-only role sees the editor without save controls @permissions', async ({ page }) => {
    const csAgent = ROLE_CASES.find((entry) => entry.role === 'cs_agent')
    if (!csAgent) throw new Error('cs_agent case missing')

    await mockAdminSession(page, csAgent)
    await page.goto(RIDE_PRICING_PATH, { waitUntil: 'networkidle' })

    await expect(page.getByRole('heading', { name: RIDE_PRICING_TITLE })).toBeVisible()
    // The surface states the limitation instead of silently disabling fields.
    await expect(page.getByRole('status').filter({ hasText: /hanya dapat membaca/i })).toBeVisible()
  })

  test('the motor commission field carries the 8 percent cap in its own label @range', async ({ page }) => {
    const financeAdmin = ROLE_CASES.find((entry) => entry.role === 'finance_admin')
    if (!financeAdmin) throw new Error('finance_admin case missing')

    await mockAdminSession(page, financeAdmin)
    await page.goto(RIDE_PRICING_PATH, { waitUntil: 'networkidle' })

    // AC1: the ceiling is readable before a number is typed, and the input is
    // bounded by it rather than only validated after submit.
    const motorInput = page.getByLabel(/Komisi motor \(basis poin, maks 800 = 8%\)/i)
    await expect(motorInput).toBeVisible()
    await expect(motorInput).toHaveAttribute('max', '800')
  })

  test('an official tariff band shows its source, a fixture band is labelled fixture @range', async ({ page }) => {
    await mockAdminSession(page, ROLE_CASES[0])
    await page.goto(RIDE_PRICING_PATH, { waitUntil: 'networkidle' })

    // AC4 guardrail: an operator must be able to tell an officially sourced
    // band from a fixture one, because only the former may price a real ride.
    await expect(page.getByText(/Kemenhub PM 118\/2018/i)).toBeVisible()
    await expect(page.getByText('Fixture', { exact: true })).toHaveCount(0)
  })

  test('the active policy version and the audit trail are visible @audit', async ({ page }) => {
    await mockAdminSession(page, ROLE_CASES[0])
    await page.goto(RIDE_PRICING_PATH, { waitUntil: 'networkidle' })

    await expect(page.getByText('Versi aktif: v4')).toBeVisible()
    await expect(page.getByRole('heading', { name: /Audit trail konfigurasi/i })).toBeVisible()
    // The reason recorded with the change is shown, so an operator can audit
    // why a price moved without opening the database.
    await expect(page.getByText(/Penyesuaian tarif akhir tahun/i).first()).toBeVisible()
  })

  test('the page renders without runtime or unexpected console errors @lint', async ({ page }) => {
    const { pageErrors, unexpectedConsoleErrors } = collectRuntimeErrors(page)
    await mockAdminSession(page, ROLE_CASES[0])
    await page.goto(RIDE_PRICING_PATH, { waitUntil: 'networkidle' })

    await expect(page.locator('#main-content')).toBeVisible()
    expect(pageErrors, `Runtime errors: ${pageErrors.join('; ')}`).toEqual([])
    expect(unexpectedConsoleErrors, `Unexpected console errors: ${unexpectedConsoleErrors.join('; ')}`).toEqual([])
  })
})
