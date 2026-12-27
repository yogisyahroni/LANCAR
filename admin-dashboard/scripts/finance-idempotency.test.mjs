// Penjaga idempotency jalur uang untuk admin-dashboard.
//
// Kenapa ada: sepuluh mutasi uang di useFinanceData.ts sempat mengirim tanpa
// X-Idempotency-Key. Middleware backend bersifat fail-open tanpa header
// (backend/admin-service/src/middleware/idempotencyRequirement.ts:246-261),
// jadi tidak ada yang gagal — replay hanya tidak dicegah. Gerbang itu baru
// menolak setelah REQUIRE_IDEMPOTENCY_KEYS dinyalakan, dan saat itu alur
// pencairan akan mati dengan 428. Menjaga klien di depan jauh lebih murah.
//
// Dua invarian yang ditegakkan:
//   1. setiap mutasi uang mengirim X-Idempotency-Key;
//   2. payload-nya tidak memuat jam, karena middleware menolak 409
//      IDEMPOTENCY_KEY_CONFLICT bila kunci sama datang dengan body berbeda —
//      kunci deterministik + timestamp berarti setiap retry jadi konflik.

import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import path from 'node:path'

const here = path.dirname(fileURLToPath(import.meta.url))
const source = readFileSync(path.resolve(here, '../src/pages/useFinanceData.ts'), 'utf8')

// Rute uang yang wajib membawa kunci. Daftar ini sengaja eksplisit: rute uang
// baru harus ditambahkan dengan sadar, bukan lolos karena cocok pola.
// Penanda memakai bentuk apa adanya di sumber: sebagian rute adalah template
// literal (backtick, karena memuat ${id}), sebagian string biasa (kutip tunggal).
const MONEY_CALLS = [
  { id: 'payout-accounts/:id', marker: '/admin/finance/payout-accounts/${id}' },
  { id: 'payout-requests/:id', marker: '/admin/finance/payout-requests/${id}`,' },
  { id: 'payout-requests/:id/review-action', marker: '/admin/finance/payout-requests/${id}/review-action' },
  { id: 'payouts/dispatch-approved', marker: '/admin/finance/payouts/dispatch-approved' },
  { id: 'payouts/reconcile', marker: '/admin/finance/payouts/reconcile' },
  { id: 'payouts/:id', marker: '/admin/finance/payouts/${id}`,' },
  { id: 'payouts/batch-release', marker: '/admin/finance/payouts/batch-release' },
  { id: 'wallet-reconciliation/run', marker: '/admin/finance/wallet-reconciliation/run' },
  { id: 'closing/lock', marker: '/admin/finance/closing/lock' },
  { id: 'emergency-fund/top-up', marker: '/admin/finance/emergency-fund/top-up' },
]

// Ambil blok panggilan api.* yang memuat penanda rute, sampai penutup ");".
function callBlock(marker) {
  const at = source.indexOf(marker)
  if (at < 0) return null
  const start = source.lastIndexOf('api.', at)
  const end = source.indexOf('\n', source.indexOf(');', at))
  return source.slice(start, end < 0 ? source.length : end)
}

test('setiap mutasi uang mengirim X-Idempotency-Key', () => {
  const missing = []
  for (const { id, marker } of MONEY_CALLS) {
    const block = callBlock(marker)
    assert.ok(block, `panggilan untuk ${id} tidak ditemukan — penanda berubah?`)
    if (!block.includes('X-Idempotency-Key')) missing.push(id)
  }
  assert.deepEqual(missing, [], `mutasi uang tanpa kunci idempotency: ${missing.join(', ')}`)
})

test('payload uang tidak memuat jam (akan memicu 409 pada retry)', () => {
  const offenders = []
  for (const { id, marker } of MONEY_CALLS) {
    const block = callBlock(marker)
    if (block && block.includes('Date.now()')) offenders.push(id)
  }
  assert.deepEqual(offenders, [], `payload memuat timestamp: ${offenders.join(', ')}`)
})

test('kunci diturunkan dari payload, bukan dibangkitkan acak per percobaan', () => {
  assert.ok(
    source.includes('requestKey('),
    'helper requestKey hilang: kunci harus deterministik dari payload',
  )
  assert.ok(
    !/X-Idempotency-Key':\s*createClientId/.test(source),
    'kunci dari createClientId bersifat acak per panggilan — retry akan dianggap transaksi baru',
  )
})

// Kontrol positif: kalau ekstraksi blok rusak, dua test di atas bisa lulus
// tanpa memeriksa apa pun.
test('kontrol positif: blok panggilan benar-benar terbaca', () => {
  for (const { id, marker } of MONEY_CALLS) {
    const block = callBlock(marker)
    assert.ok(block && block.length > 30, `blok untuk ${id} terlalu pendek untuk dipercaya`)
    assert.ok(block.includes('api.'), `blok untuk ${id} tidak memuat pemanggilan api`)
  }
})
