import { expect, test, type Page } from '@playwright/test'

// RH-030 scope item 4: the ride vehicle catalog console (RH-002 backend).
//
// The catalog API existed with no consumer, so an operator could not see which
// models dispatch accepts. These tests pin the parts that make the surface safe
// to rely on: the read/write role split, the fact that a read-only role is told
// so instead of being handed dead buttons, and the exact write payloads —
// including the reason the server demands for a class override.
const EXPECTED_CONSOLE_ERROR =
  /WebSocket connection error|WebSocket connection to '.+?' failed|Authentication error: Token missing/

const CATALOG_PATH = '/vehicle-catalog'
const CATALOG_TITLE = /Katalog Kendaraan Ride/i

/**
 * Mirrors the server contract in order-service `phase_routes.go`:
 *   rideAdminReadRoles  = super_admin, admin, ops_admin, finance_admin, finance, cs_agent
 *   rideAdminWriteRoles = super_admin, ops_admin, finance_admin
 */
type RoleCase = {
  role: string
  canRead: boolean
  canWrite: boolean
}

const ROLE_CASES: RoleCase[] = [
  { role: 'super_admin', canRead: true, canWrite: true },
  { role: 'ops_admin', canRead: true, canWrite: true },
  { role: 'cs_agent', canRead: true, canWrite: false },
  // In neither list: the guard must send the user away from the route.
  { role: 'merchant_admin', canRead: false, canWrite: false },
]

type CatalogOptions = {
  models?: any[]
  createStatus?: number
  createBody?: any
}

function catalogModel(overrides: Record<string, unknown> = {}) {
  return {
    id: 'model-1',
    brand: 'Honda',
    model: 'Beat',
    vehicle_type: 'MOTOR',
    body_type: 'scooter',
    engine_cc: 110,
    powertrain: 'ICE',
    seat_count: 2,
    tier_hint: 'STANDARD',
    active: true,
    created_at: '2026-12-01T00:00:00.000Z',
    updated_at: '2026-12-01T00:00:00.000Z',
    ...overrides,
  }
}

/**
 * Installs the session, the catalog read, and records every write so a test can
 * assert the payload rather than only that a toast appeared.
 */
async function mockCatalog(page: Page, roleCase: RoleCase, options: CatalogOptions = {}) {
  const writes: { path: string; body: any; idempotencyKey: string | null }[] = []
  const reads: string[] = []

  await page.route('**/*', async (route) => {
    const request = route.request()
    const requestUrl = new URL(request.url())
    const path = requestUrl.pathname

    if (path.endsWith('/auth/web/me')) {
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

    if (path.endsWith('/admin/ride/vehicle-catalog') && request.method() === 'GET') {
      reads.push(requestUrl.searchParams.toString())
      // Mirror the server: a role outside the read list gets 403, so a client
      // guard regression cannot quietly show the catalog to the wrong audience.
      await route.fulfill({
        status: roleCase.canRead ? 200 : 403,
        contentType: 'application/json',
        body: JSON.stringify(
          roleCase.canRead
            ? { success: true, data: options.models ?? [catalogModel()] }
            : { success: false, code: 'ERR_FORBIDDEN', message: 'Forbidden: insufficient role' },
        ),
      })
      return
    }

    if (path.endsWith('/admin/ride/vehicle-catalog') && request.method() === 'POST') {
      writes.push({
        path,
        body: request.postDataJSON?.() ?? null,
        idempotencyKey: request.headers()['x-idempotency-key'] ?? null,
      })
      const status = options.createStatus ?? 201
      await route.fulfill({
        status,
        contentType: 'application/json',
        body: JSON.stringify(
          status === 201
            ? { success: true, data: catalogModel(options.createBody) }
            : options.createBody ?? { success: false, code: 'ERR_CONFLICT', message: 'Model already exists' },
        ),
      })
      return
    }

    if (path.includes('/admin/ride/vehicles/') && request.method() === 'POST') {
      writes.push({
        path,
        body: request.postDataJSON?.() ?? null,
        idempotencyKey: request.headers()['x-idempotency-key'] ?? null,
      })
      await route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify({ success: true, data: catalogModel() }),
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

  return { writes, reads }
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

test.describe('RH-030 vehicle catalog console @ride @catalog', () => {
  for (const roleCase of ROLE_CASES) {
    test(`${roleCase.role} ${roleCase.canRead ? 'can read' : 'is refused'} the vehicle catalog`, async ({ page }) => {
      await mockCatalog(page, roleCase)
      await page.goto(CATALOG_PATH, { waitUntil: 'networkidle' })

      if (roleCase.canRead) {
        await expect(page.getByRole('heading', { name: CATALOG_TITLE })).toBeVisible()
      } else {
        await expect(page.getByRole('heading', { name: CATALOG_TITLE })).toHaveCount(0)
        await expect(page).toHaveURL(/\/dashboard/)
      }
    })
  }

  test('a read-only role is told it can only read, not handed dead buttons @permissions', async ({ page }) => {
    const csAgent = ROLE_CASES.find((entry) => entry.role === 'cs_agent')
    if (!csAgent) throw new Error('cs_agent case missing')

    await mockCatalog(page, csAgent)
    await page.goto(CATALOG_PATH, { waitUntil: 'networkidle' })

    // The limitation is stated rather than silently disabled.
    await expect(page.getByRole('status').filter({ hasText: /hanya dapat membaca/i })).toBeVisible()
    await expect(page.getByRole('button', { name: /Tambah model/i })).toBeDisabled()
  })

  test('an empty catalog says so, and does not look like a failed load @states', async ({ page }) => {
    await mockCatalog(page, ROLE_CASES[0], { models: [] })
    await page.goto(CATALOG_PATH, { waitUntil: 'networkidle' })

    await expect(page.getByText(/Katalog kosong untuk filter ini/i)).toBeVisible()
    // A blank table and a failed request must not look the same to an operator.
    await expect(page.getByRole('alert')).toHaveCount(0)
  })

  test('the filter is sent to the server, not applied only in the browser @filters', async ({ page }) => {
    const { reads } = await mockCatalog(page, ROLE_CASES[0])
    await page.goto(CATALOG_PATH, { waitUntil: 'networkidle' })

    await expect.poll(() => reads.length).toBeGreaterThan(0)

    await page.getByRole('button', { name: /^Mobil$/ }).click()
    await expect.poll(() => reads.some((query) => query.includes('vehicle_type=CAR'))).toBe(true)

    // Unchecking the inactive toggle must narrow the server query too: hiding the
    // checkbox client-side would still count inactive models in the totals.
    await page.getByRole('checkbox', { name: /Tampilkan model nonaktif/i }).uncheck()
    await expect.poll(() => reads.some((query) => query.includes('include_inactive=false'))).toBe(true)
  })

  test('adding a model sends the catalog payload with an idempotency key @write', async ({ page }) => {
    const { writes } = await mockCatalog(page, ROLE_CASES[0])
    await page.goto(CATALOG_PATH, { waitUntil: 'networkidle' })

    await page.getByLabel('Merek').fill('Yamaha')
    await page.getByLabel('Model', { exact: true }).fill('NMAX')
    await page.getByLabel(/Kapasitas mesin \(cc\)/).fill('155')
    await page.getByRole('button', { name: /Tambah model/i }).click()

    await expect.poll(() => writes.length).toBeGreaterThan(0)
    expect(writes[0].body?.brand).toBe('Yamaha')
    expect(writes[0].body?.model).toBe('NMAX')
    expect(writes[0].body?.vehicle_type).toBe('MOTOR')
    expect(writes[0].body?.powertrain).toBe('ICE')
    expect(writes[0].body?.engine_cc).toBe(155)
    // A retried create must be deduplicated server-side.
    expect(writes[0].idempotencyKey).toBeTruthy()
  })

  test('a duplicate model reports the conflict instead of a generic failure @write', async ({ page }) => {
    await mockCatalog(page, ROLE_CASES[0], {
      createStatus: 409,
      createBody: { success: false, code: 'ERR_CONFLICT', message: 'Model already exists' },
    })
    await page.goto(CATALOG_PATH, { waitUntil: 'networkidle' })

    await page.getByLabel('Merek').fill('Honda')
    await page.getByLabel('Model', { exact: true }).fill('Beat')
    await page.getByRole('button', { name: /Tambah model/i }).click()

    // "already exists, change its class" is a different instruction than "save failed".
    await expect(page.getByText(/sudah ada di katalog/i)).toBeVisible()
  })

  test('a class override refuses to submit without a reason, then sends it @audit', async ({ page }) => {
    const { writes } = await mockCatalog(page, ROLE_CASES[0])
    await page.goto(CATALOG_PATH, { waitUntil: 'networkidle' })

    await page.getByRole('button', { name: /Honda Beat/i }).click()
    const save = page.getByRole('button', { name: /Simpan kelas/i })
    // The server rejects a reasonless override, so the surface must not send one.
    await expect(save).toBeDisabled()
    await expect(page.getByText(/Alasan wajib diisi/i)).toBeVisible()

    await page.getByLabel(/Alasan \(masuk audit\)/).fill('Kendaraan lebih besar dari model standar')
    await expect(save).toBeEnabled()
    await page.getByLabel('Kelas').selectOption('CHAINED')
    await save.click()

    await expect.poll(() => writes.length).toBeGreaterThan(0)
    expect(writes[0].path).toContain('/admin/ride/vehicles/model-1/service-class')
    expect(writes[0].body?.service_class).toBe('CHAINED')
    expect(writes[0].body?.reason).toBe('Kendaraan lebih besar dari model standar')
  })

  test('setting a verification status sends it on the vehicle route @write', async ({ page }) => {
    const { writes } = await mockCatalog(page, ROLE_CASES[0])
    await page.goto(CATALOG_PATH, { waitUntil: 'networkidle' })

    await page.getByRole('button', { name: /Honda Beat/i }).click()
    await page.getByRole('button', { name: /^Setujui$/ }).click()

    await expect.poll(() => writes.length).toBeGreaterThan(0)
    expect(writes[0].path).toContain('/admin/ride/vehicles/model-1/verification')
    expect(writes[0].body?.status).toBe('approved')
  })

  test('an inactive model is labelled rather than hidden silently @states', async ({ page }) => {
    await mockCatalog(page, ROLE_CASES[0], {
      models: [catalogModel(), catalogModel({ id: 'model-2', brand: 'Toyota', model: 'Avanza', vehicle_type: 'CAR', active: false })],
    })
    await page.goto(CATALOG_PATH, { waitUntil: 'networkidle' })

    // An operator must be able to tell a retired model from a live one, because
    // dispatch treats them differently.
    await expect(page.getByText('Nonaktif').first()).toBeVisible()
    await expect(page.getByText(/1 nonaktif/i)).toBeVisible()
  })

  test('the page renders without runtime or unexpected console errors @lint', async ({ page }) => {
    const { pageErrors, unexpectedConsoleErrors } = collectRuntimeErrors(page)
    await mockCatalog(page, ROLE_CASES[0])
    await page.goto(CATALOG_PATH, { waitUntil: 'networkidle' })

    await expect(page.locator('#main-content')).toBeVisible()
    expect(pageErrors, `Runtime errors: ${pageErrors.join('; ')}`).toEqual([])
    expect(unexpectedConsoleErrors, `Unexpected console errors: ${unexpectedConsoleErrors.join('; ')}`).toEqual([])
  })
})
