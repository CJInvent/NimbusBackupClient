// The i18n audit's rules, each shown to fail on its own sample
// (scripts/i18n-audit-fixtures, docs/V4-GUI-AUDIT.md S4).
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { auditSource } from '../scripts/i18n-audit.mjs'

const dir = fileURLToPath(new URL('../scripts/i18n-audit-fixtures/', import.meta.url))
const kinds = (file) => auditSource(readFileSync(dir + file, 'utf8'), file).map((f) => f.kind)

for (const [file, kind] of [
  ['jsx-text.jsx', 'jsx-text'], ['attr.jsx', 'attr:placeholder'], ['showStatus.js', 'showStatus'],
  ['fallback.js', 'fallback'], ['non-ascii.js', 'non-ascii'],
]) {
  test(`${file} fails as ${kind}`, () => assert.ok(kinds(file).includes(kind), kinds(file).join(',')))
}

test('what is allowed stays allowed', () => {
  const ok = (src, name = 'x.jsx') => assert.deepEqual(auditSource(src, name), [])
  ok("const a = t('reloadTree')")
  ok("{ value: 'fr', label: 'Français' }, // i18n-ok: a language's own name", 'x.js')
  ok("showStatus('✅ ' + t('saved'), 'success')", 'x.js')
  ok('<span>{t(\'x\')}</span>')
})
