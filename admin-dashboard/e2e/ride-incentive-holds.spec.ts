import { expect, test, type Page } from '@playwright/test'

// RH-016 butir 3: the incentive hold queue console.
//
// The backend route (`GET /ride/incentive-holds/pending`) shipped before this
// screen, and without a screen the queue was reachable only by somebody who
// hand-built the request. These tests pin what makes the surface trustworthy:
// the amounts are shown as the server sent them, a role the server refuses is
// told so instead of being handed an empty page that looks like "no holds", and
// an empty queue is distinguishable from a failure.
const EXPECTED_CONSOLE_ERROR =
  /WebSocket connection error|WebSocket connection to '.+?' failed|Authentication error: Token missing/

const HOLDS_PATH = '/ride-incentive-holds'
const HOLDS_TITLE = /Antrean Tahanan Insentif/i

type RoleCase = {
  role: string
  allowedByServer: boolean
}

const ROLE_CASES: RoleCase[] = [
  // Mirrors the server rule in order-service `ride_incentive_hold_handler.go`:
  // staff only. The client does not duplicate that list, so what is tested here
  // is that the refusal is surfaced, not re-decided.
  { role: 'admin', allowedByServer: true },
  { role: 'ops_admin', allowedByServer: true },
  { role: 'courier', allowedByServer: false },
  { role: 'customer', allowedByServer: false },
]

function holdFixture(overrides: Record<string, unknown> = {}) {
  return {
    order_id: '11111111-1111-1111-1111-111111111111',
    driver_id: '22222222-2222-2222-2222-222222222222',
    courier_name: 'Budi Uji',
    held_idr: 1500,
    fare_idr: 30000,
    driver_net_payout_idr: 24000,
    offered_at: '2026-12-18T10:00:00.000Z',
    waiting_hours: 26,
    ...overrides,
  }
}

type HoldsOptions = {
  holds?: any[]
  status?: number
}

async function mockHolds(page: Page, roleCase: RoleCase, options: HoldsOptions = {}) {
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

    if (path.endsWith('/ride/incentive-holds/pending')) {
      reads.push(requestUrl.search)
      const status = options.status ?? (roleCase.allowedByServer ? 200 : 403)
      await route.fulfill({
        status,
        contentType: 'application/json',
        body: JSON.stringify(
          status === 200
            ? { success: true, data: { holds: options.holds ?? [holdFixture()], count: (options.holds ?? [holdFixture()]).length } }
            : { success: false, code: 'RIDE_INCENTIVE_HOLD_QUEUE_FORBIDDEN', message: 'Only staff can read the incentive hold queue' },
        ),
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

  return { reads }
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

test.describe('RH-016 incentive hold queue console @ride @incentive-holds', () => {
  for (const roleCase of ROLE_CASES) {
    test(`${roleCase.role} ${roleCase.allowedByServer ? 'reads' : 'is refused by'} the hold queue`, async ({ page }) => {
      await mockHolds(page, roleCase)
      await page.goto(HOLDS_PATH, { waitUntil: 'networkidle' })

      await expect(page.getByRole('heading', { name: HOLDS_TITLE })).toBeVisible()

      if (roleCase.allowedByServer) {
        await expect(page.getByText(/ditahan/).first()).toBeVisible()
      } else {
        // The refusal must be visible as a refusal. Rendering an empty list here
        // would read as "no holds today", which is the opposite of the truth.
        await expect(page.getByText(/Gagal memuat antrean tahanan insentif/)).toBeVisible()
        await expect(page.getByText(/Tidak ada tahanan yang menunggu/)).toHaveCount(0)
      }
    })
  }

  test('shows the withheld amount and payout exactly as the server sent them @money', async ({ page }) => {
    const { pageErrors, unexpectedConsoleErrors } = collectRuntimeErrors(page)
    await mockHolds(page, ROLE_CASES[0], {
      holds: [holdFixture({ held_idr: 1500, fare_idr: 30000, driver_net_payout_idr: 24000 })],
    })
    await page.goto(HOLDS_PATH, { waitUntil: 'networkidle' })

    const body = page.locator('body')
    // Nominal uang adalah dasar keputusan peninjau: dibulatkan atau dihilangkan
    // akan mengubah keputusan yang diambil.
    await expect(body).toContainText('1.500')
    await expect(body).toContainText('30.000')
    await expect(body).toContainText('24.000')
    // 26 jam harus terbaca sebagai hari, bukan "26 jam": peninjau memilah
    // berdasarkan berapa lama uang sudah berhenti.
    await expect(body).toContainText('1 hari menunggu')
    await expect(body).toContainText('Budi Uji')

    expect(pageErrors).toEqual([])
    expect(unexpectedConsoleErrors).toEqual([])
  })

  test('an empty queue is distinguishable from a failure @empty', async ({ page }) => {
    await mockHolds(page, ROLE_CASES[0], { holds: [] })
    await page.goto(HOLDS_PATH, { waitUntil: 'networkidle' })

    await expect(page.getByText(/Tidak ada tahanan yang menunggu/)).toBeVisible()
    await expect(page.getByText(/Gagal memuat antrean tahanan insentif/)).toHaveCount(0)
  })
})
