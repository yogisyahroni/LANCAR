import { expect, test, type Page } from '@playwright/test'

// RH-030 acceptance criteria, driver-approval half:
//   AC1: an operator can approve or reject a courier application, and rejection
//        carries a reason,
//   AC4: the surface refuses to approve an incomplete applicant rather than
//        letting the click fail at the server.
//
// The harness mocks REST and runs no socket server, so the realtime handshake
// failure is expected noise and is filtered out — same contract as the
// ride-pricing spec.
const EXPECTED_CONSOLE_ERROR =
  /WebSocket connection error|WebSocket connection to '.+?' failed|Authentication error: Token missing/

const APPLICATIONS_PATH = '/courier-applications'
const HEADING = /On-Demand Courier Review/i

/** Every document the checklist requires; the page derives `allPassed` from these. */
const ALL_DOCUMENTS = {
  ktp: true,
  sim: true,
  stnk: true,
  skpd: true,
  vehicle_photo: true,
  skck: true,
  bank_account: true,
}

/** Every vehicle rule the checklist requires. */
const ALL_RULES = {
  vehicle_age_max_8_years: true,
  vehicle_cc_max_250: true,
  four_stroke_engine: true,
  not_trail_sport_touring: true,
  skpd_tax_active: true,
  sim_active: true,
}

type ApplicantOptions = {
  documents?: Record<string, boolean>
  rules?: Record<string, boolean>
}

function applicant({ documents = ALL_DOCUMENTS, rules = ALL_RULES }: ApplicantOptions = {}) {
  return {
    id: 'applicant-1',
    full_name: 'Budi Santoso',
    email: 'budi@fixture.test',
    phone_number: '081200000001',
    vehicle_plate: 'B 1234 XYZ',
    nik: '3174000000000001',
    vehicle_brand: 'Honda',
    vehicle_model: 'Beat',
    vehicle_year: 2022,
    vehicle_cc: 110,
    engine_type: '4 tak',
    bank_code: 'BCA',
    bank_account_number: '1234567890',
    bank_account_name: 'Budi Santoso',
    verification_status: 'pending',
    document_count: Object.values(documents).filter(Boolean).length,
    onboarding_checklist: { documents, rules },
    documents: Object.entries(documents)
      .filter(([, passed]) => passed)
      .map(([docType]) => ({ doc_type: docType, file_url: `/uploads/${docType}.jpg` })),
    service_capabilities: [],
  }
}

/**
 * Installs the admin session and the courier endpoints, recording every
 * state-changing request so a test can assert the exact payload the UI sent
 * rather than only that a toast appeared.
 */
async function mockApplications(page: Page, options: { applications: any[] }) {
  const writes: { method: string; path: string; body: any }[] = []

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

    if (path.includes('/admin/courier-applications/')) {
      await route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify({ data: options.applications }),
      })
      return
    }

    if (path.includes('/admin/couriers/') && request.method() === 'PATCH') {
      writes.push({
        method: request.method(),
        path,
        body: request.postDataJSON?.() ?? null,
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

  return { writes }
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

test.describe('RH-030 courier approval console @ride @approval', () => {
  test('an incomplete applicant cannot be approved @guard', async ({ page }) => {
    // One document missing and one vehicle rule failing: the page must refuse to
    // offer approval instead of letting the server reject the click.
    await mockApplications(page, {
      applications: [
        applicant({
          documents: { ...ALL_DOCUMENTS, skck: false },
          rules: { ...ALL_RULES, vehicle_age_max_8_years: false },
        }),
      ],
    })
    await page.goto(APPLICATIONS_PATH, { waitUntil: 'networkidle' })

    await expect(page.getByRole('heading', { name: HEADING })).toBeVisible()
    await expect(page.getByRole('button', { name: /Approve Courier/i })).toBeDisabled()
    await expect(page.getByText(/belum memenuhi semua requirement/i)).toBeVisible()
  })

  test('a complete applicant can be approved and the status is sent @approval', async ({ page }) => {
    const { writes } = await mockApplications(page, { applications: [applicant()] })
    await page.goto(APPLICATIONS_PATH, { waitUntil: 'networkidle' })

    const approve = page.getByRole('button', { name: /Approve Courier/i })
    await expect(approve).toBeEnabled()
    await approve.click()

    await expect.poll(() => writes.length).toBeGreaterThan(0)
    // The status vocabulary is the server contract: capitalised "Active".
    expect(writes[0].method).toBe('PATCH')
    expect(writes[0].path).toContain('/admin/couriers/applicant-1/status')
    expect(writes[0].body?.status).toBe('Active')
  })

  test('rejecting sends a reason, because a rejection without one is unreadable @approval', async ({ page }) => {
    const { writes } = await mockApplications(page, { applications: [applicant()] })
    await page.goto(APPLICATIONS_PATH, { waitUntil: 'networkidle' })

    await page.getByRole('button', { name: /^Reject$/ }).click()

    await expect.poll(() => writes.length).toBeGreaterThan(0)
    expect(writes[0].body?.status).toBe('Rejected')
    expect(typeof writes[0].body?.reason).toBe('string')
    expect((writes[0].body?.reason as string).length).toBeGreaterThan(10)
  })

  test('an empty queue states that there is nothing to review @states', async ({ page }) => {
    await mockApplications(page, { applications: [] })
    await page.goto(APPLICATIONS_PATH, { waitUntil: 'networkidle' })

    // An empty state that looks like a failed load is a defect; the surface has
    // to say which one it is.
    await expect(page.getByText(/Belum ada kandidat pada status ini/i)).toBeVisible()
  })

  test('the queue and status filters refetch with the selected values @filters', async ({ page }) => {
    const requested: string[] = []
    await page.route('**/*', async (route) => {
      const request = route.request()
      const requestUrl = new URL(request.url())
      const path = requestUrl.pathname

      if (path.endsWith('/auth/web/me')) {
        await route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: JSON.stringify({
            user: { id: 'ops', name: 'Ops', role: 'super_admin', permissions: ['experience.read'] },
          }),
        })
        return
      }
      if (path.includes('/admin/courier-applications/')) {
        requested.push(`${path}?${requestUrl.searchParams.toString()}`)
        await route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: JSON.stringify({ data: [] }),
        })
        return
      }
      if (request.resourceType() === 'xhr' || request.resourceType() === 'fetch') {
        await route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ data: [] }) })
        return
      }
      await route.continue()
    })

    await page.goto(APPLICATIONS_PATH, { waitUntil: 'networkidle' })
    // The default view is pending applications on the on-demand channel.
    await expect.poll(() => requested.some((url) => url.includes('status=pending'))).toBe(true)

    await page.getByRole('button', { name: /^Disetujui$/ }).click()
    await expect.poll(() => requested.some((url) => url.includes('status=approved'))).toBe(true)
  })

  test('the page renders without runtime or unexpected console errors @lint', async ({ page }) => {
    const { pageErrors, unexpectedConsoleErrors } = collectRuntimeErrors(page)
    await mockApplications(page, { applications: [applicant()] })
    await page.goto(APPLICATIONS_PATH, { waitUntil: 'networkidle' })

    await expect(page.locator('#main-content')).toBeVisible()
    expect(pageErrors, `Runtime errors: ${pageErrors.join('; ')}`).toEqual([])
    expect(unexpectedConsoleErrors, `Unexpected console errors: ${unexpectedConsoleErrors.join('; ')}`).toEqual([])
  })
})
