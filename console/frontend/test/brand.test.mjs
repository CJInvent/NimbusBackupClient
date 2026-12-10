// The MSP's branding accent (lib/brand.js): the control server's own default
// is not a brand accent, so each theme keeps its own default.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { brandOf, brandAccent, accentText } from '../src/lib/brand.js'

const accentOf = (accent) => brandOf({ branding: { accent } }).accent

test("the server's default accent and the legacy seed are no brand accent", () => {
  for (const v of ['#e57000', '#E57000', '#3d7dd8', '#3D7DD8']) {
    assert.equal(accentOf(v), '', v)
    assert.equal(brandAccent(v), '', v)
  }
})

test('any other #rrggbb is the brand accent, lower-cased', () => {
  assert.equal(accentOf('#336699'), '#336699')
  assert.equal(accentOf('#AbCdEf'), '#abcdef')
  assert.equal(accentOf('#d97a28'), '#d97a28', 'a color the MSP picked is theirs, even one a theme uses')
})

test('anything else is no accent', () => {
  for (const v of [undefined, null, '', ' ', '#abc', '#abcdef80', 'red', 'e57000', '#e57000 ', '#33669g', 123, '#336699;}x{']) {
    assert.equal(accentOf(v), '', String(v))
  }
  assert.equal(brandOf(null).accent, '')
  assert.equal(brandOf({}).accent, '')
})

test('text on the accent is black or white by luminance', () => {
  assert.equal(accentText('#336699'), '#ffffff')
  assert.equal(accentText('#ffeb3b'), '#111111')
})
