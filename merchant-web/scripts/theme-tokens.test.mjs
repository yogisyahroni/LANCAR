import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync, readdirSync, statSync } from 'node:fs'
import { join, relative } from 'node:path'
import { fileURLToPath } from 'node:url'

const rootDir = fileURLToPath(new URL('..', import.meta.url))
const cssPath = join(rootDir, 'src', 'index.css')
const css = readFileSync(cssPath, 'utf8')

function declarations(selector) {
  const start = css.indexOf(`${selector} {`)
  assert.notEqual(start, -1, `missing ${selector} block`)
  const body = css.slice(css.indexOf('{', start) + 1, css.indexOf('\n}', start))
  const values = {}
  for (const line of body.split('\n')) {
    const match = line.match(/--([a-z0-9-]+):\s*([^;]+);/)
    if (match) values[`--${match[1]}`] = match[2].trim()
  }
  return values
}

function themeUtilities() {
  const start = css.indexOf('@theme inline {')
  const body = css.slice(css.indexOf('{', start) + 1, css.indexOf('\n}', start))
  const mapping = {}
  for (const line of body.split('\n')) {
    const match = line.match(/--color-([a-z0-9-]+):\s*var\((--tembus-[a-z0-9-]+)\);/)
    if (match) mapping[match[1]] = match[2]
  }
  return mapping
}

const light = declarations(':root')
const dark = declarations('.dark')
const utilities = themeUtilities()

function channel(value) {
  const hex = value.replace('#', '')
  return [0, 2, 4].map((offset) => parseInt(hex.slice(offset, offset + 2), 16) / 255)
}

function luminance(value) {
  const [r, g, b] = channel(value).map((c) => (c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4))
  return 0.2126 * r + 0.7152 * g + 0.0722 * b
}

function contrast(foreground, background) {
  const a = luminance(foreground)
  const b = luminance(background)
  return (Math.max(a, b) + 0.05) / (Math.min(a, b) + 0.05)
}

// Text/icon pairs that appear on the migrated screens. 4.5 is WCAG AA for body
// text, 3.0 for the tertiary "faint" label role and other non-body affordances.
const PAIRS = [
  ['text', 'surface', 4.5],
  ['text', 'background', 4.5],
  ['text', 'surface-subtle', 4.5],
  ['text-secondary', 'surface', 4.5],
  ['muted', 'surface', 4.5],
  ['muted', 'surface-subtle', 4.5],
  ['faint', 'surface', 3],
  ['faint', 'surface-subtle', 3],
  ['on-primary', 'primary-solid', 4.5],
  ['on-accent', 'accent', 4.5],
  ['on-accent', 'accent-bright', 4.5],
  ['on-error', 'error-solid', 4.5],
  ['on-inverse', 'inverse-surface', 4.5],
  ['error', 'error-surface', 4.5],
  ['warning', 'warning-surface', 4.5],
  ['info', 'info-surface', 4.5],
  ['success', 'success-surface', 4.5],
  ['primary', 'primary-soft', 4.5],
]

test('dark mode redefines every semantic token', () => {
  const lightKeys = Object.keys(light).sort()
  assert.ok(lightKeys.length >= 30, `expected a full token set, found ${lightKeys.length}`)
  assert.deepEqual(Object.keys(dark).sort(), lightKeys)
})

test('every themed utility resolves to a declared token', () => {
  const names = Object.keys(utilities)
  assert.ok(names.length >= 30, `expected a full utility map, found ${names.length}`)
  for (const [name, token] of Object.entries(utilities)) {
    assert.ok(light[token], `${name} references undeclared ${token}`)
    assert.ok(dark[token], `${name} references ${token} without a dark value`)
  }
})

test('dark mode meets the same AA thresholds as light mode', () => {
  const failures = []
  for (const [foreground, background, minimum] of PAIRS) {
    const fg = dark[`--tembus-${foreground}`]
    const bg = dark[`--tembus-${background}`]
    assert.ok(fg && bg, `missing dark token for ${foreground}/${background}`)
    const ratio = contrast(fg, bg)
    if (ratio < minimum) failures.push(`${foreground} on ${background}: ${ratio.toFixed(2)} < ${minimum}`)
  }
  assert.deepEqual(failures, [])
})

test('theme preference key is shared by the bootstrap and the provider', () => {
  const html = readFileSync(join(rootDir, 'index.html'), 'utf8')
  const provider = readFileSync(join(rootDir, 'src', 'providers', 'ThemeProvider.tsx'), 'utf8')
  for (const source of [html, provider]) {
    assert.match(source, /'tembus-theme'/, 'theme storage key drifted')
    assert.match(source, /classList\.toggle\('dark'/)
  }
})

function sourceFiles(directory) {
  return readdirSync(directory).flatMap((entry) => {
    const full = join(directory, entry)
    if (statSync(full).isDirectory()) return sourceFiles(full)
    return /\.(ts|tsx)$/.test(entry) ? [full] : []
  })
}

const LITERAL = /(?:bg|text|border|ring|from|to|via|divide|shadow|hover:bg|hover:text|focus:border|accent|fill|stroke)-(?:zinc|gray|slate|neutral|stone|red|orange|amber|yellow|lime|green|emerald|teal|cyan|sky|blue|indigo|violet|purple|fuchsia|pink|rose|white|black)\b|#[0-9a-fA-F]{3,8}\b/

test('migrated screens use semantic tokens only', () => {
  const offences = []
  for (const file of sourceFiles(join(rootDir, 'src'))) {
    const lines = readFileSync(file, 'utf8').split('\n')
    lines.forEach((line, index) => {
      // The printed receipt is a standalone print document, not a themed surface.
      if (line.includes('printWindow.document.write')) return
      if (LITERAL.test(line)) offences.push(`${relative(rootDir, file)}:${index + 1}: ${line.trim()}`)
    })
  }
  assert.deepEqual(offences, [])
})
