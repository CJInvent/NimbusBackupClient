// The font choice (docs/V4-GUI-AUDIT.md 4.10): Inter by default, Easy-read
// stored and applied as html[data-font="easyread"], and both faces built.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync, existsSync, readdirSync } from 'node:fs'
import { fileURLToPath } from 'node:url'

const attrs = {}
globalThis.document = { documentElement: {
  setAttribute: (k, v) => { attrs[k] = v }, removeAttribute: (k) => { delete attrs[k] } } }
const store = {}
globalThis.localStorage = { getItem: (k) => store[k] ?? null, setItem: (k, v) => { store[k] = String(v) }, removeItem: (k) => { delete store[k] } }
const { storedFont, saveFont, applyFont, FONT_KEY } = await import('../src/lib/font.js')

test('the default is Inter: no attribute, nothing stored', () => {
  assert.equal(storedFont(), 'default')
  applyFont(storedFont())
  assert.equal(attrs['data-font'], undefined)
})

test('Easy-read is stored and selects the attribute; back to default clears both', () => {
  saveFont('easyread')
  assert.equal(store[FONT_KEY], 'easyread')
  assert.equal(attrs['data-font'], 'easyread')
  assert.equal(storedFont(), 'easyread')
  saveFont('default')
  assert.equal(store[FONT_KEY], undefined)
  assert.equal(attrs['data-font'], undefined)
})

test('the pre-paint script applies the stored choice before the first paint', () => {
  const html = readFileSync(fileURLToPath(new URL('../index.html', import.meta.url)), 'utf8')
  assert.match(html, /localStorage\.getItem\('nimbus\.font'\) === 'easyread'/)
  assert.match(html, /setAttribute\('data-font', 'easyread'\)/)
})

test('the CSS: Inter is the default face, Easy-read restores OpenDyslexic', () => {
  // index.css only imports the section files; the rules are in them.
  const dir = fileURLToPath(new URL('../src/styles/', import.meta.url))
  const css = readdirSync(dir).filter((f) => f.endsWith('.css')).map((f) => readFileSync(dir + f, 'utf8')).join('\n')
  assert.match(css, /--nc-font:\s+"Inter"/)
  assert.match(css, /html\[data-font="easyread"\]\s*\{\s*--nc-font:\s*"OpenDyslexic"/)
})

test('both faces are in the build output', { skip: !existsSync(fileURLToPath(new URL('../dist/assets', import.meta.url))) }, () => {
  const files = readdirSync(fileURLToPath(new URL('../dist/assets', import.meta.url)))
  assert.ok(files.some((f) => /^inter-latin-400-normal.*\.woff2$/.test(f)), 'Inter 400 latin')
  assert.ok(files.some((f) => /^inter-latin-ext-700-normal.*\.woff2$/.test(f)), 'Inter 700 latin-ext')
  assert.ok(files.some((f) => /^opendyslexic-latin-400-normal.*\.woff2$/.test(f)), 'OpenDyslexic')
})
