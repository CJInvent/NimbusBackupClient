// The MSP's branding accent (lib/brand.js): the control server's own default
// is not a brand accent, so each theme keeps its own default.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { brandOf, brandAccent, accentText, defaultSwatchColor, DEFAULT_ACCENT } from '../src/lib/brand.js'

const accentOf = (accent) => brandOf({ branding: { accent } }).accent

test("the server's default accent is no brand accent", () => {
  for (const v of ['#e57000', '#E57000']) {
    assert.equal(accentOf(v), '', v)
    assert.equal(brandAccent(v), '', v)
  }
})

test('a saved #3d7dd8 is the brand accent, as in the portal and on the recovery media', () => {
  assert.equal(accentOf('#3d7dd8'), '#3d7dd8')
  assert.equal(brandAccent('#3D7DD8'), '#3d7dd8')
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

test('the default swatch shows the brand accent, else the built-in orange', () => {
  assert.equal(DEFAULT_ACCENT, '#e57000')
  assert.equal(defaultSwatchColor(brandOf({ branding: { accent: '#336699' } })), '#336699')
  assert.equal(defaultSwatchColor(brandOf({ branding: { accent: '#3D7DD8' } })), '#3d7dd8', 'a saved old blue is the brand')
  assert.equal(defaultSwatchColor(brandOf({ branding: { accent: '#e57000' } })), '#e57000')
  assert.equal(defaultSwatchColor(brandOf(null)), '#e57000')
  assert.equal(defaultSwatchColor(undefined), '#e57000')
  assert.equal(defaultSwatchColor({ accent: 'red' }), '#e57000')
})
