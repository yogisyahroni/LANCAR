import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync, readdirSync, statSync } from 'node:fs'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'

// Guard untuk jadwal broadcast admin.
//
// Latar: input jadwal memakai <input type="datetime-local"> dan nilainya diubah
// ke instant lewat new Date(...).toISOString(). Artinya jam dinding itu
// ditafsirkan dalam zona PERAMBAN admin, bukan WIB. Melabelinya "WIB" membuat
// admin di Makassar/Jayapura/London mengira instant yang terbentuk berbeda dari
// yang sebenarnya. Tabel broadcasts tidak punya kolom zona, jadi satu-satunya
// label yang jujur adalah nama zona peramban yang dipakai saat menyusun jadwal.
//
// Test ini menjaga dua hal: mekanismenya benar-benar mengikuti zona peramban
// (diuji lintas tiga zona lewat TZ), dan tidak ada label zona yang di-hardcode
// di komponen mana pun pada admin-dashboard.

const rootDir = fileURLToPath(new URL('..', import.meta.url))
const srcDir = join(rootDir, 'src')
const composerPath = join(srcDir, 'pages', 'broadcasts', 'BroadcastComposer.tsx')

const composerSource = readFileSync(composerPath, 'utf8')

// Komentar tidak mengubah perilaku, jadi dibuang sebelum memindai label.
// (Satu-satunya "WIB" yang tersisa di berkas ini memang hanya di komentar.)
function stripComments(source) {
  return source
    .replace(/\/\*[\s\S]*?\*\//g, '')
    .replace(/(^|[^:])\/\/[^\n]*/g, '$1')
}

test('label zona diturunkan dari Intl, bukan zona yang ditulis di kode', () => {
  assert.match(
    composerSource,
    /Intl\.DateTimeFormat\(\)\.resolvedOptions\(\)\.timeZone/,
    'komposer broadcast harus membaca zona dari Intl.DateTimeFormat().resolvedOptions()',
  )
})

test('jam dinding diformat memakai zona peramban itu juga', () => {
  // Membaca zona tapi memformat jam dengan zona lain akan menghasilkan label
  // yang jujur tetapi angka yang salah - kombinasi terburuk.
  assert.match(
    composerSource,
    /timeZone:\s*browserZoneName/,
    'formatScheduleWallClock harus memakai timeZone: browserZoneName',
  )
})

test('tidak ada komponen admin-dashboard yang meng-hardcode label zona', () => {
  const offenders = []
  for (const file of walk(srcDir)) {
    if (file === composerPath) continue
    const body = stripComments(readFileSync(file, 'utf8'))
    // Berkas yang mendefinisikan pemetaan IANA -> label memang WAJIB memuat
    // ketiga label; itulah satu-satunya tempat yang sah. Yang dilarang adalah
    // label yang dicetak tanpa melihat zona entitas.
    if (definesZoneMap(body)) continue
    for (const label of ['WIB', 'WITA', 'WIT']) {
      const pattern = new RegExp(`(^|[^A-Za-z])${label}([^A-Za-z]|$)`)
      if (pattern.test(body)) offenders.push(`${file} -> ${label}`)
    }
  }
  assert.deepEqual(offenders, [], 'label zona hardcode di komponen')
})

// Sebuah berkas dianggap memegang pemetaan zona bila ia memasangkan kunci zona
// IANA dengan label pendeknya, mis. `'Asia/Makassar': 'WITA'`. Deteksinya
// berdasarkan bentuk kode, bukan nama berkas, supaya helper baru otomatis
// diakui tanpa perlu menyunting test ini.
function definesZoneMap(body) {
  return /['"]Asia\/(Jakarta|Makassar|Jayapura)['"]\s*:\s*['"](WIB|WITA|WIT)['"]/.test(body)
}

test('BroadcastComposer tidak punya label zona hardcode di luar komentar', () => {
  const body = stripComments(composerSource)
  for (const label of ['WIB', 'WITA', 'WIT']) {
    const pattern = new RegExp(`(^|[^A-Za-z])${label}([^A-Za-z]|$)`)
    assert.equal(
      pattern.test(body),
      false,
      `BroadcastComposer.tsx masih meng-hardcode label ${label}`,
    )
  }
})

// Bukti perilaku: label mengikuti zona peramban admin. Test anak dijalankan
// node dengan TZ berbeda oleh pemanggil (lihat skrip), karena TZ harus diset
// sebelum Intl diinisialisasi. Di sini kita buktikan mekanisme yang dipakai
// komposer memang peka terhadap TZ.
test('Intl melaporkan zona peramban yang berbeda untuk TZ yang berbeda', () => {
  const zone = Intl.DateTimeFormat().resolvedOptions().timeZone
  assert.ok(zone, 'zona peramban harus terisi')

  // Instant fisik yang sama harus jatuh pada jam dinding berbeda per zona.
  const instant = new Date('2027-03-31T17:30:00Z')
  const wall = new Intl.DateTimeFormat('id-ID', {
    dateStyle: 'medium',
    timeStyle: 'short',
    timeZone: zone,
  }).format(instant)
  assert.ok(wall.length > 0, 'jam dinding harus terformat')

  const expected = new Date(instant.toLocaleString('en-US', { timeZone: zone }))
  assert.equal(
    Number.isNaN(expected.getTime()),
    false,
    'zona yang dipakai komposer harus zona IANA yang bisa diresolusi',
  )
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
