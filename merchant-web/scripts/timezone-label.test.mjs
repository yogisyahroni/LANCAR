import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync, readdirSync, statSync } from 'node:fs'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'

import { zoneShortLabel, localHourLabel } from '../src/lib/timezone-label.ts'

const rootDir = fileURLToPath(new URL('..', import.meta.url))
const srcDir = join(rootDir, 'src')

// Label zona harus berasal dari entitas, bukan dari zona perangkat. Test ini
// menjaga dua hal sekaligus: pemetaan IANA yang benar, dan tidak adanya label
// zona yang di-hardcode di JSX/TSX (yang membuat merchant WITA terbaca "WIB").
test('zoneShortLabel maps Indonesian IANA zones to their short labels', () => {
  assert.equal(zoneShortLabel('Asia/Jakarta'), 'WIB')
  assert.equal(zoneShortLabel('Asia/Makassar'), 'WITA')
  assert.equal(zoneShortLabel('Asia/Jayapura'), 'WIT')
})

test('zoneShortLabel keeps unmapped zones honest instead of guessing WIB', () => {
  assert.equal(zoneShortLabel('Asia/Singapore'), 'Asia/Singapore')
  assert.equal(zoneShortLabel('Europe/London'), 'Europe/London')
})

test('zoneShortLabel returns empty for missing or blank timezone', () => {
  assert.equal(zoneShortLabel(''), '')
  assert.equal(zoneShortLabel(undefined), '')
  assert.equal(zoneShortLabel(null), '')
  assert.equal(zoneShortLabel('   '), '')
})

test('localHourLabel reads the instant in the entity zone, not the device zone', () => {
  // Instant fisik yang sama: 2027-03-31 17:30 UTC.
  const instant = '2027-03-31T17:30:00Z'
  assert.equal(localHourLabel(instant, 'Asia/Jakarta'), '00:30')
  assert.equal(localHourLabel(instant, 'Asia/Makassar'), '01:30')
  assert.equal(localHourLabel(instant, 'Asia/Jayapura'), '02:30')
})

test('localHourLabel refuses to guess when the zone is missing or unknown', () => {
  assert.equal(localHourLabel('2027-03-31T17:30:00Z', ''), null)
  assert.equal(localHourLabel('2027-03-31T17:30:00Z', undefined), null)
  assert.equal(localHourLabel('2027-03-31T17:30:00Z', 'Not/AZone'), null)
  assert.equal(localHourLabel(null, 'Asia/Jakarta'), null)
  assert.equal(localHourLabel('not-a-date', 'Asia/Jakarta'), null)
})

function walk(dir) {
  const out = []
  for (const entry of readdirSync(dir)) {
    const full = join(dir, entry)
    if (statSync(full).isDirectory()) out.push(...walk(full))
    else if (full.endsWith('.tsx') || full.endsWith('.ts')) out.push(full)
  }
  return out
}

// Hardcode "WIB" pernah membuat "Jam tersibuk" salah label untuk merchant
// Makassar/Jayapura. Label hanya boleh hidup di tabel pemetaan.
test('no component hardcodes an Indonesian zone label', () => {
  const offenders = []
  for (const file of walk(srcDir)) {
    if (file.endsWith(join('lib', 'timezone-label.ts'))) continue
    const body = readFileSync(file, 'utf8')
    for (const label of ['WIB', 'WITA', 'WIT']) {
      const pattern = new RegExp(`(^|[^A-Za-z])${label}([^A-Za-z]|$)`)
      if (pattern.test(body)) offenders.push(`${file} -> ${label}`)
    }
  }
  assert.deepEqual(offenders, [], 'label zona hardcode di komponen')
})
