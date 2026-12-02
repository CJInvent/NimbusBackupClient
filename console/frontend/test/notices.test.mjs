// The notice rules (lib/notices.js) and the symbols module (lib/symbols.js),
// docs/V4-GUI-AUDIT.md 4.3 and 4.5, step S7.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { noticeReducer, noticeSymbol, initialNotice } from '../src/lib/notices.js'
import { SYMBOLS } from '../src/lib/symbols.js'
import translations from '../src/i18n/translations.js'

const run = (actions) => actions.reduce(noticeReducer, initialNotice)
const progress = (message) => ({ type: 'progress', message })
const result = (message, tone) => ({ type: 'result', message, tone })
const error = (message) => ({ type: 'error', message })

test('progress is replaced by what happens next', () => {
  assert.deepEqual(run([progress('Reading'), result('Done', 'ok')]), { kind: 'result', tone: 'ok', message: 'Done' })
  assert.deepEqual(run([progress('Reading'), error('Broke')]), { kind: 'error', tone: 'error', message: 'Broke' })
})

test('an error stays until it is dismissed', () => {
  const failed = run([error('Broke'), progress('Retrying'), result('Saved', 'ok')])
  assert.equal(failed.kind, 'error')
  assert.equal(failed.message, 'Broke')
  assert.equal(noticeReducer(failed, { type: 'dismiss' }), null)
  assert.equal(run([error('First'), error('Second')]).message, 'Second', 'a newer error replaces an older one')
})

test('a result keeps its tone and defaults to ok', () => {
  assert.equal(run([result('Heads up', 'warn')]).tone, 'warn')
  assert.equal(run([{ type: 'result', message: 'x' }]).tone, 'ok')
})

test('each notice draws the symbol of its state', () => {
  assert.equal(noticeSymbol(null), null)
  assert.equal(noticeSymbol(run([progress('x')])), 'running')
  assert.equal(noticeSymbol(run([result('x', 'ok')])), 'success')
  assert.equal(noticeSymbol(run([result('x', 'warn')])), 'warning')
  assert.equal(noticeSymbol(run([result('x', 'info')])), null)
  assert.equal(noticeSymbol(run([error('x')])), 'failure')
})

test('nothing in the notice code runs on a timer', () => {
  for (const f of ['src/lib/notices.js', 'src/hooks/useNotices.js', 'src/screens/frame/Notice.jsx', 'src/hooks/useDialog.js', 'src/components/Dialog.jsx']) {
    const src = readFileSync(fileURLToPath(new URL('../' + f, import.meta.url)), 'utf8')
    assert.ok(!/setTimeout|setInterval/.test(src), `${f} uses a timer`)
  }
})

test('every symbol has a label in all three languages', () => {
  for (const [name, s] of Object.entries(SYMBOLS)) {
    assert.ok(s.glyph && s.label, name)
    for (const lang of ['en', 'fr', 'es']) assert.ok(translations[lang][s.label], `${lang} lacks ${s.label}`)
  }
})
