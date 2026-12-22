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
  ['jsx-text.jsx', 'jsx-text'], ['attr.jsx', 'attr:placeholder'], ['notify.js', 'notify'],
  ['fallback.js', 'fallback'], ['non-ascii.js', 'non-ascii'], ['showStatus.js', 'showStatus'],
  ['native-dialog.js', 'native-dialog'], ['emoji.jsx', 'emoji'],
]) {
  test(`${file} fails as ${kind}`, () => assert.ok(kinds(file).includes(kind), kinds(file).join(',')))
}

test('an emoji is refused outside the symbols module', () => {
  assert.deepEqual(auditSource("const g = '✅'", 'src/lib/format.js').map((f) => f.kind), ['emoji'])
  assert.deepEqual(auditSource('<span>⭐</span>', 'x.jsx').map((f) => f.kind), ['emoji'])
})

test('what is allowed stays allowed', () => {
  const ok = (src, name = 'x.jsx') => assert.deepEqual(auditSource(src, name), [])
  ok("const a = t('reloadTree')")
  ok("{ value: 'fr', label: 'Français' }, // i18n-ok: a language's own name", 'x.js')
  ok("notify.ok(t('saved'))", 'x.js')
  ok("const choose = () => onConfirm(path)", 'x.js')
  ok("if (!(await ask({ message: t('x') }))) return", 'x.js')
  ok("export const SYMBOLS = { success: { glyph: '✅', label: 'symSuccess' } }", 'src/lib/symbols.js')
  ok("// Copyright © the authors", 'x.js')
  ok('<span>{t(\'x\')}</span>')
})

test('the complete source audit accepts translation catalogs', async () => {
  const { execFileSync } = await import('node:child_process')
  execFileSync(process.execPath, [fileURLToPath(new URL('../scripts/i18n-audit.mjs', import.meta.url))], { stdio: 'pipe' })
})
