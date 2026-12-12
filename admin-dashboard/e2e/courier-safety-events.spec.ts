import { expect, test, type Page } from '@playwright/test'

// RH-030 acceptance criteria, SOS half:
//   AC1: an operator can acknowledge and resolve a live safety event,
//   AC4: the action is idempotent (a retry must not double-resolve) and the
//        surface only offers the actions the event actually supports.
//
// Same harness contract as ride-pricing: REST is mocked, the socket handshake
// error is expected noise.
const EXPECTED_CONSOLE_ERROR =
  /WebSocket connection error|WebSocket connection to '.+?' failed|Authentication error: Token missing/

const SAFETY_PATH = '/courier-safety-events'
const HEADING = /Safety Events/i

type SafetyEventOptions = {
  status?: string
  severity?: string
  actions?: { action: string; available: boolean }[]
  queueCode?: string
}

function safetyEvent({
  status = 'open',
  severity = 'critical',
  actions = [
    { action: 'safety_escalation', available: true },
    { action: 'safety_review', available: true },
  ],
  queueCode = 'safety_emergency',
}: SafetyEventOptions = {}) {
  return {
    id: 'event-1',
    event_type: 'sos',
    severity,
    status,
    message: 'Kurir menekan tombol SOS saat perjalanan berlangsung.',
    courier_name: 'Budi Santoso',
    order_id: 'order-1',
    created_at: '2026-12-12T07:00:00.000Z',
    routing: { queueCode },
    issue: { reported_party: 'courier', issue_code: 'sos_panic' },
    references: { location_captured: false, conversation_id: null },
    supported_actions: actions,
  }
}

/**
 * Installs the session and the safety endpoints, recording writes with their
 * request headers so idempotency can be asserted rather than assumed.
 */
async function mockSafety(page: Page, options: { events: any[] }) {
  const writes: { method: string; path: string; body: any; idempotencyKey: string | null }[] = []
  const queueRequests: string[] = []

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
            id: 'ops-admin-fixture',
            name: 'Ops Admin Fixture',
            email: 'ops@fixture.test',
            role: 'super_admin',
            permissions: ['experience.read'],
          },
        }),
      })
      return
    }

    if (path.endsWith('/admin/courier-support/queue')) {
      queueRequests.push(requestUrl.searchParams.toString())
      await route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify({ data: options.events }),
      })
      return
    }

    if (path.includes('/admin/courier-safety-events/') && request.method() === 'PATCH') {
      writes.push({
        method: request.method(),
        path,
        body: request.postDataJSON?.() ?? null,
        idempotencyKey: request.headers()['x-idempotency-key'] ?? null,
      })
      await route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify({ success: true, data: {} }),
      })
      return
    }

    if (request.resourceType() === 'xhr' || request.resourceType() === 'fetch') {
      await route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify({ data: [] }),
      })
      return
    }

    await route.continue()
  })

  return { writes, queueRequests }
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

test.describe('RH-030 SOS console @ride @safety', () => {
  test('a live SOS shows its severity, queue and reporter @states', async ({ page }) => {
    await mockSafety(page, { events: [safetyEvent()] })
    await page.goto(SAFETY_PATH, { waitUntil: 'networkidle' })

    await expect(page.getByRole('heading', { name: HEADING })).toBeVisible()
    await expect(page.getByRole('heading', { name: 'SOS' })).toBeVisible()
    // The queue an operator is answering is stated, not inferred.
    await expect(page.getByText('Safety emergency').first()).toBeVisible()
    await expect(page.getByText(/target: courier/i)).toBeVisible()
    // Privacy guard: with no captured location the surface says so rather than
    // rendering an empty map or a zero coordinate.
    await expect(page.getByText(/Lokasi tidak dikirim/i)).toBeVisible()
  })

  test('acknowledging sends acknowledged with an idempotency key @action', async ({ page }) => {
    const { writes } = await mockSafety(page, { events: [safetyEvent()] })
    await page.goto(SAFETY_PATH, { waitUntil: 'networkidle' })

    await page.getByRole('button', { name: /Acknowledge/i }).click()

    await expect.poll(() => writes.length).toBeGreaterThan(0)
    expect(writes[0].method).toBe('PATCH')
    expect(writes[0].path).toContain('/admin/courier-safety-events/event-1')
    expect(writes[0].body?.status).toBe('acknowledged')
    // AC4: a retried action must be deduplicated server-side.
    expect(writes[0].idempotencyKey).toBeTruthy()
  })

  test('resolving sends resolved with an idempotency key @action', async ({ page }) => {
    const { writes } = await mockSafety(page, { events: [safetyEvent()] })
    await page.goto(SAFETY_PATH, { waitUntil: 'networkidle' })

    await page.getByRole('button', { name: /^Resolve$/ }).click()

    await expect.poll(() => writes.length).toBeGreaterThan(0)
    expect(writes[0].body?.status).toBe('resolved')
    expect(writes[0].idempotencyKey).toBeTruthy()
  })

  test('a resolved event offers no acknowledge or resolve control @guard', async ({ page }) => {
    await mockSafety(page, { events: [safetyEvent({ status: 'resolved' })] })
    await page.goto(SAFETY_PATH, { waitUntil: 'networkidle' })

    await expect(page.getByRole('heading', { name: 'SOS' })).toBeVisible()
    // Re-opening a closed event must not be one click away.
    await expect(page.getByRole('button', { name: /Acknowledge/i })).toHaveCount(0)
    await expect(page.getByRole('button', { name: /^Resolve$/ })).toHaveCount(0)
  })

  test('an event without escalation support offers no safety actions @guard', async ({ page }) => {
    await mockSafety(page, {
      events: [safetyEvent({ actions: [{ action: 'support_request', available: true }] })],
    })
    await page.goto(SAFETY_PATH, { waitUntil: 'networkidle' })

    // The buttons follow supported_actions, so an unrelated event cannot be
    // acknowledged through a surface that does not serve it.
    await expect(page.getByRole('heading', { name: 'SOS' })).toBeVisible()
    await expect(page.getByRole('button', { name: /Acknowledge/i })).toHaveCount(0)
  })

  test('the queue filter refetches with the selected queue code @filters', async ({ page }) => {
    const { queueRequests } = await mockSafety(page, { events: [safetyEvent()] })
    await page.goto(SAFETY_PATH, { waitUntil: 'networkidle' })

    // The default view asks for every queue, with no filter param.
    await expect.poll(() => queueRequests.length).toBeGreaterThan(0)
    expect(queueRequests[0]).toBe('')

    await page.getByRole('button', { name: 'Safety review' }).click()
    await expect.poll(() => queueRequests.some((query) => query.includes('queue_code=safety_review'))).toBe(true)
  })

  test('an empty queue states that nothing is active @states', async ({ page }) => {
    await mockSafety(page, { events: [] })
    await page.goto(SAFETY_PATH, { waitUntil: 'networkidle' })

    await expect(page.getByText(/Belum ada safety event aktif/i)).toBeVisible()
  })

  test('the page renders without runtime or unexpected console errors @lint', async ({ page }) => {
    const { pageErrors, unexpectedConsoleErrors } = collectRuntimeErrors(page)
    await mockSafety(page, { events: [safetyEvent()] })
    await page.goto(SAFETY_PATH, { waitUntil: 'networkidle' })

    await expect(page.locator('#main-content')).toBeVisible()
    expect(pageErrors, `Runtime errors: ${pageErrors.join('; ')}`).toEqual([])
    expect(unexpectedConsoleErrors, `Unexpected console errors: ${unexpectedConsoleErrors.join('; ')}`).toEqual([])
  })
})
