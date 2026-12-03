// The vendor audit catches what it must (docs/V4-GUI-AUDIT.md S3): one
// failing sample per rule, and the allowed credit passes.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { writeFileSync, mkdtempSync } from 'node:fs'
import { join } from 'node:path'
import { tmpdir } from 'node:os'
import { audit } from '../scripts/vendor-audit.mjs'

const sample = (text) => {
  const p = join(mkdtempSync(join(tmpdir(), 'vendor-')), 'x.jsx')
  writeFileSync(p, text)
  return audit([p])
}

test('the vendor, tracking and third-party origins are refused', () => {
  assert.equal(sample('const a = "RDEM Systems"').length, 1)
  assert.equal(sample('href="?utm_source=x"').length, 1)
  assert.equal(sample('<img src="https://cdn.vendor-cdn.net/logo.webp" />').length, 1)
  assert.equal(sample('fetch("http://tracker.vendor.io/")').length, 1)
})

test('the GPL credit and SVG namespaces are allowed', () => {
  assert.deepEqual(sample('<a href="https://github.com/tizbac/proxmoxbackupclient_go">x</a>'), [])
  assert.deepEqual(sample('<svg xmlns="http://www.w3.org/2000/svg" />'), [])
  assert.deepEqual(sample('const t = "Nimbus Backup"'), [])
  assert.deepEqual(sample('    basedOn: "Based on x by Tiziano Bacocco and y by RDEM Systems",'), [])
  assert.equal(sample('    appSubtitle: "Backup client - RDEM Systems",').length, 1)
  assert.deepEqual(sample('placeholder="https://pbs.example.com:8007"'), [])
  assert.equal(sample('src="https://example.com.evil.net/x"').length, 1)
})
