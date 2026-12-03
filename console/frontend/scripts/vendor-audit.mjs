// The console carries no third party (docs/V4-GUI-AUDIT.md S3, 4.12).
//
// Fails on any trace of the upstream vendor ("rdem"), any tracking parameter
// ("utm_"), and any link or image to another origin in src/ or index.html.
// The console's logo is the MSP's, sent by its own control server as a data
// URL; its links are the MSP's support contact, which arrives at run time.
// Allowed: the GPL credit's upstream repository, the XML namespaces an
// inline SVG declares, and the credit line itself (`basedOn:` in the
// catalogs): while their code remains, the GPL notice names the upstream
// copyright holders, RDEM Systems among them (docs/UPSTREAM-DISTANCE.md
// section 6). That is attribution, not branding. Runs in `prebuild` and
// `npm test`.
import { readdirSync, readFileSync, statSync } from 'node:fs'
import { join, relative } from 'node:path'
import { fileURLToPath } from 'node:url'

const root = fileURLToPath(new URL('..', import.meta.url))
const ALLOW = [
  'https://github.com/tizbac/proxmoxbackupclient_go', // the GPL credit
  'http://www.w3.org/2000/svg',
]
const RULES = [
  [/rdem/i, 'the upstream vendor'],
  [/utm_/i, 'a tracking parameter'],
  [/https?:\/\/[^\s'"`)<>]+/gi, 'a third-party link or image'],
]

function files(dir) {
  return readdirSync(dir).flatMap((n) => {
    const p = join(dir, n)
    return statSync(p).isDirectory() ? files(p) : /\.(jsx?|mjs|css|html)$/.test(n) ? [p] : []
  })
}

export function audit(paths) {
  const out = []
  for (const p of paths) {
    readFileSync(p, 'utf8').split('\n').forEach((line, i) => {
      if (/^\s*basedOn: "/.test(line)) return // the GPL credit (see above)
      for (const [re, what] of RULES) {
        for (const m of line.matchAll(new RegExp(re.source, re.flags.includes('g') ? re.flags : re.flags + 'g'))) {
          if (ALLOW.some((a) => m[0].startsWith(a))) continue
          // Placeholders on the reserved example domains (RFC 2606) are
          // hints in a form field, not a link anywhere.
          if (/^https?:\/\/([a-z0-9-]+\.)*example(\.(com|org|net))?(:\d+)?(\/|$)/i.test(m[0])) continue
          out.push(`${relative(root, p)}:${i + 1}: ${what}: ${m[0]}`)
        }
      }
    })
  }
  return out
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  const found = audit([...files(join(root, 'src')), join(root, 'index.html')])
  if (found.length) {
    console.error('vendor-audit: the console must carry no third party:\n  ' + found.join('\n  '))
    process.exit(1)
  }
  console.log('vendor-audit: OK')
}
