// Every [NB-xxxx] code the service or the console can return reads in the
// window's language: a catalog key err_NBxxxx in en, fr and es
// (lib/messages.js; gui/errcodes.go states the contract).
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync, readdirSync } from 'node:fs'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'
import translations from '../src/i18n/translations.js'

const repo = fileURLToPath(new URL('../../../', import.meta.url))
const goFiles = (dir) => readdirSync(dir, { withFileTypes: true }).flatMap((e) =>
  e.isDirectory() ? (e.name === 'node_modules' || e.name === 'frontend' ? [] : goFiles(join(dir, e.name)))
    : e.name.endsWith('.go') && !e.name.endsWith('_test.go') ? [join(dir, e.name)] : [])

// The disk-image browser's codes put their figures inside the base rather
// than after " :: ", so a translation would drop them; S10 (Restore)
// restates them in the contract and words them. Nothing may join this list.
const PENDING_S10 = new Set(['3401', '3402', '3403', '3410', '3412', '3413', '3414', '3415', '3416', '3419',
  '3420', '3421', '3424', '3425', '3426', '3427', '3428', '3429', '3430'])

test('every coded error has a translation in all three languages', () => {
  const codes = new Set()
  for (const f of [...goFiles(join(repo, 'gui')), ...goFiles(join(repo, 'console'))]) {
    for (const m of readFileSync(f, 'utf8').matchAll(/"\[NB-(\d{4})\]/g)) codes.add(m[1])
  }
  assert.ok(codes.size > 30, `found only ${codes.size} codes; the scan no longer matches the sources`)
  const missing = []
  for (const c of [...codes].sort().filter((c) => !PENDING_S10.has(c))) {
    for (const lang of ['en', 'fr', 'es']) if (!translations[lang]['err_NB' + c]) missing.push(`${lang}:NB-${c}`)
  }
  assert.deepEqual(missing, [])
})

// S9: the handshake's answers read as sentences in each language, the code
// kept, the server's own words (if any) after it.
test('a refused backup reads in the window\'s language', async () => {
  const { localizeMessage } = await import('../src/lib/messages.js')
  for (const lang of ['en', 'fr', 'es']) {
    const t = (k) => translations[lang][k] ?? k
    for (const code of ['2014', '2015', '2016', '2017', '2018', '2019', '2020', '2021']) {
      const out = localizeMessage(t, `[NB-${code}] english base :: Not now.`)
      assert.ok(out.startsWith(`[NB-${code}] ${translations[lang]['err_NB' + code]}`), `${lang} ${code}: ${out}`)
      assert.ok(out.endsWith(': Not now.'), 'the detail is kept')
    }
  }
})
