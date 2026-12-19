import { expect, test, type Page } from '@playwright/test'

// RH-017 butir 1: the ride abuse appeal queue console.
//
// `GET /ride/abuse/appeals/pending` shipped before this screen. Without a screen an
// adjudicator received an appeal id out of band, so an appeal past its L7 deadline
// raised no signal anywhere — nothing enumerated it. These tests pin what makes the
// surface trustworthy rather than merely present:
//
//   - a refusal is shown as a refusal, not as an empty queue that reads "nothing to do";
//   - the SLA comes from the server (`sla_hours_remaining`) and is not recomputed in
//     the browser, because two sources of truth can disagree about lateness;
//   - the decision form cannot submit without a note, since the server rejects empty
//     notes and a button that only ever fails is a trap.
const EXPECTED_CONSOLE_ERROR =
  /WebSocket connection error|WebSocket connection to '.+?' failed|Authentication error: Token missing/

const QUEUE_PATH = '/ride-appeals'
const QUEUE_TITLE = /Antrean Banding Ride/i

type RoleCase = {
  role: string
  allowedByServer: boolean
}

// Mirrors `domain.IsAdminRole` in order-service ride_abuse_appeal_handler.go `Pending`.
// The client does not duplicate this list, so what is tested is that the refusal is
// surfaced, not re-decided in the browser.
const ROLE_CASES: RoleCase[] = [
  { role: 'admin', allowedByServer: true },
  { role: 'ops_admin', allowedByServer: true },
  { role: 'courier', allowedByServer: false },
  { role: 'customer', allowedByServer: false },
]

function appealFixture(overrides: Record<string, unknown> = {}) {
  return {
    appeal_id: 'aaaaaaaa-1111-4111-8111-111111111111',
    escalation_id: 'bbbbbbbb-2222-4222-8222-222222222222',
    subject_id: 'cccccccc-3333-4333-8333-333333333333',
    reason: 'Kurir berhenti di titik jemput, penumpang tidak hadir.',
    status: 'SUBMITTED',
    submitted_at: '2026-12-17T02:00:00.000Z',
    sla_state: 'running',
    sla_elapsed_hours: 30,
    sla_hours_remaining: 34,
    ...overrides,
  }
}

type QueueOptions = {
  appeals?: any[]
  status?: number
  reviewStatus?: number
}

async function mockQueue(page: Page, roleCase: RoleCase, options: QueueOptions = {}) {
  const reviews: { url: string; body: any }[] = []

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

    if (path.endsWith('/ride/abuse/appeals/pending')) {
      const status = options.status ?? (roleCase.allowedByServer ? 200 : 403)
      const appeals = options.appeals ?? [appealFixture()]
      await route.fulfill({
        status,
        contentType: 'application/json',
        body: JSON.stringify(
          status === 200
            ? { success: true, data: { appeals, count: appeals.length } }
            : {
                success: false,
                code: 'RIDE_ABUSE_QUEUE_FORBIDDEN',
                message: 'Only staff can read the appeal queue',
              },
        ),
      })
      return
    }

    if (/\/ride\/abuse\/appeals\/[^/]+\/review$/.test(path)) {
      reviews.push({ url: request.url(), body: request.postDataJSON() })
      const status = options.reviewStatus ?? 200
      await route.fulfill({
        status,
        contentType: 'application/json',
        body: JSON.stringify(
          status === 200 ? { success: true, data: { status: 'UPHELD' } } : { success: false, error: 'note is required' },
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

  return { reviews }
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

test.describe('RH-017 ride abuse appeal queue @ride @appeal-queue', () => {
  for (const roleCase of ROLE_CASES) {
    test(`${roleCase.role} ${roleCase.allowedByServer ? 'reads' : 'is refused by'} the appeal queue`, async ({
      page,
    }) => {
      await mockQueue(page, roleCase)
      await page.goto(QUEUE_PATH, { waitUntil: 'networkidle' })

      await expect(page.getByRole('heading', { name: QUEUE_TITLE })).toBeVisible()

      if (roleCase.allowedByServer) {
        await expect(page.getByText(/SUBMITTED/).first()).toBeVisible()
      } else {
        // Rendering an empty list here would read as "no appeals today", the
        // opposite of a refusal.
        await expect(page.getByText(/Gagal memuat antrean banding/)).toBeVisible()
        await expect(page.getByText(/Tidak ada banding yang menunggu/)).toHaveCount(0)
      }
    })
  }

  // The SLA is the server's number. If the screen recomputed it from `submitted_at`
  // the two could disagree, and the reviewer would see a different deadline than the
  // one the system enforces.
  test('renders the server SLA rather than recomputing it @sla', async ({ page }) => {
    const { pageErrors, unexpectedConsoleErrors } = collectRuntimeErrors(page)
    await mockQueue(page, ROLE_CASES[0], {
      appeals: [appealFixture({ sla_hours_remaining: 34, sla_elapsed_hours: 30 })],
    })
    await page.goto(QUEUE_PATH, { waitUntil: 'networkidle' })

    const body = page.locator('body')
    // 34 sisa jam harus terbaca sebagai "Sisa 1 hari" (34/24 dibulatkan ke bawah).
    await expect(body).toContainText('Sisa 1 hari')
    await expect(body).toContainText('30 jam berjalan')
    await expect(body).toContainText('Kurir berhenti di titik jemput')

    expect(pageErrors).toEqual([])
    expect(unexpectedConsoleErrors).toEqual([])
  })

  test('an appeal past its deadline is marked overdue @sla', async ({ page }) => {
    await mockQueue(page, ROLE_CASES[0], {
      appeals: [appealFixture({ sla_hours_remaining: -2, sla_elapsed_hours: 70 })],
    })
    await page.goto(QUEUE_PATH, { waitUntil: 'networkidle' })

    // Lewat tenggat harus terbaca sebagai lewat tenggat, bukan "Sisa -2 jam".
    await expect(page.locator('body')).toContainText('Lewat tenggat')
  })

  test('the decision form refuses to submit without a note @review', async ({ page }) => {
    await mockQueue(page, ROLE_CASES[0])
    await page.goto(QUEUE_PATH, { waitUntil: 'networkidle' })

    await page.getByRole('button', { name: /Tinjau/ }).first().click()

    const submit = page.getByRole('button', { name: /Simpan keputusan/ })
    // Server menolak catatan kosong; tombol yang selalu gagal adalah jebakan.
    await expect(submit).toBeDisabled()
    await expect(page.getByText(/Pilih keputusan dan isi catatan/)).toBeVisible()

    await page.getByRole('button', { name: /Eskalasi dipertahankan/ }).click()
    await expect(submit).toBeDisabled()

    await page.getByLabel(/Catatan keputusan banding/).fill('Bukti menunjukkan penumpang tidak hadir.')
    await expect(submit).toBeEnabled()
  })

  test('a submitted decision reaches the server with the chosen status and note @review', async ({ page }) => {
    const { reviews } = await mockQueue(page, ROLE_CASES[0])
    await page.goto(QUEUE_PATH, { waitUntil: 'networkidle' })

    await page.getByRole('button', { name: /Tinjau/ }).first().click()
    await page.getByRole('button', { name: /Eskalasi dibatalkan/ }).click()
    await page.getByLabel(/Catatan keputusan banding/).fill('Penumpang tidak hadir; eskalasi dibatalkan.')
    await page.getByRole('button', { name: /Simpan keputusan/ }).click()

    await expect.poll(() => reviews.length).toBe(1)
    expect(reviews[0].body.status).toBe('REVERSED')
    expect(reviews[0].body.note).toBe('Penumpang tidak hadir; eskalasi dibatalkan.')
    // Keputusan harus dikirim ke banding yang dipilih, bukan yang lain.
    expect(reviews[0].url).toContain(appealFixture().appeal_id)
  })

  test('an empty queue is distinguishable from a failure @empty', async ({ page }) => {
    await mockQueue(page, ROLE_CASES[0], { appeals: [] })
    await page.goto(QUEUE_PATH, { waitUntil: 'networkidle' })

    await expect(page.getByText(/Tidak ada banding yang menunggu/)).toBeVisible()
    await expect(page.getByText(/Gagal memuat antrean banding/)).toHaveCount(0)
  })
})
