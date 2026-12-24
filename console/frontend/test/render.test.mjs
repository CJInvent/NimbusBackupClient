// Render tests for the GUI's screens (docs/V4-GUI-AUDIT.md section 5, S2).
//
// Every screen component is rendered on the server (react-dom/server) from
// a fixture, through vite so the JSX compiles exactly as the build compiles
// it, and its text is compared with the stored snapshot
// (render.snapshots.json). A change to what a screen says is therefore a
// change to that file, made on purpose:
//   UPDATE_SNAPSHOTS=1 npm test
//
// Also checked here: a component renders, it does not fetch (no screen file
// reaches the Wails bindings), and no source file grows past 250 lines
// (section 4.11; the catalogs are one file per screen per language, and the
// styles are split by section, so the rule covers CSS as well).
import { test, before, after } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync, writeFileSync, readdirSync, existsSync } from 'node:fs'
import { join, relative } from 'node:path'
import { fileURLToPath } from 'node:url'
import { createElement } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { createServer } from 'vite'
import { cases } from './cases.mjs'

// The same clock, time zone and locale on every machine: elapsed times read
// Date.now(), and dates are written with toLocaleString().
Date.now = () => Date.parse('2026-10-16T17:00:00Z')
const toLocale = Date.prototype.toLocaleString
Date.prototype.toLocaleString = function (locales, opts) {
  return toLocale.call(this, locales ?? 'en-US', { timeZone: 'America/Chicago', ...opts })
}

const root = fileURLToPath(new URL('..', import.meta.url))
const snapFile = join(root, 'test', 'render.snapshots.json')
let vite
let lang = 'en'
globalThis.localStorage = { getItem: (k) => (k === 'language' ? lang : null), setItem: () => {}, removeItem: () => {} }

before(async () => {
  vite = await createServer({ root, configFile: false, logLevel: 'error', appType: 'custom', server: { middlewareMode: true, hmr: false }, esbuild: { jsx: 'automatic' } })
})
after(async () => { await vite.close() })

const decode = (s) => s.replace(/&#x27;/g, "'").replace(/&quot;/g, '"').replace(/&lt;/g, '<').replace(/&gt;/g, '>').replace(/&#(\d+);/g, (_, n) => String.fromCharCode(Number(n))).replace(/&amp;/g, '&')

// The text a person reads: text nodes one per line, and the attributes that
// carry words (title, placeholder, aria-label, alt, value of an option).
export const textOf = (html) => {
  const out = []
  const re = /<([^>]+)>|([^<]+)/g
  let m
  while ((m = re.exec(html))) {
    if (m[2] !== undefined) {
      const tx = decode(m[2]).trim()
      if (tx) out.push(tx)
      continue
    }
    for (const a of m[1].matchAll(/\b(title|placeholder|aria-label|alt)="([^"]*)"/g)) {
      if (a[2]) out.push(`[${a[1]}] ${decode(a[2])}`)
    }
  }
  return out.join('\n')
}

const render = async ([name, file, props, language = 'en']) => {
  lang = language
  const { I18nProvider } = await vite.ssrLoadModule('/src/i18n/i18nContext.jsx')
  // 'path.jsx#Name' renders a named export (several small screens in a file).
  const [path, exp = 'default'] = file.split('#')
  const mod = await vite.ssrLoadModule(path)
  const html = renderToStaticMarkup(createElement(I18nProvider, null, createElement(mod[exp], props)))
  return { name, html, text: textOf(html) }
}

test('every screen renders as its snapshot says', async () => {
  const update = process.env.UPDATE_SNAPSHOTS === '1'
  const stored = existsSync(snapFile) ? JSON.parse(readFileSync(snapFile, 'utf8')) : {}
  const next = {}
  const failures = []
  for (const c of cases) {
    const { name, text } = await render(c)
    assert.ok(text.length > 0, `${name} rendered nothing`)
    next[name] = text
    if (!update && stored[name] !== text) failures.push(name)
  }
  if (update) {
    writeFileSync(snapFile, JSON.stringify(next, null, 2) + '\n')
    return
  }
  const stale = Object.keys(stored).filter(k => !(k in next))
  assert.deepEqual(stale, [], 'snapshots with no case (remove them with UPDATE_SNAPSHOTS=1)')
  assert.deepEqual(failures, [], 'rendered text differs from render.snapshots.json')
})

test('every screen component has a render case', () => {
  const covered = new Set(cases.map(c => c[1].split('#')[0]))
  // Rendered inside another case rather than on their own.
  const inside = new Set(['/src/screens/restore/TreeNode.jsx', '/src/screens/status/StatusPanel.jsx', '/src/screens/status/StorageTiles.jsx'])
  const files = walk(join(root, 'src', 'screens')).filter(f => f.endsWith('.jsx')).map(f => '/' + relative(root, f))
  const missing = files.filter(f => !covered.has(f) && !inside.has(f))
  assert.deepEqual(missing, [])
})

test('a screen renders what it is given and never calls the service', () => {
  const offenders = walk(join(root, 'src', 'screens'))
    .filter(f => f.endsWith('.jsx'))
    .filter(f => /lib\/bindings|window\.go|window\.runtime/.test(readFileSync(f, 'utf8')))
    .map(f => relative(root, f))
  assert.deepEqual(offenders, [], 'fetching belongs in a hook (docs/V4-GUI-AUDIT.md 4.11)')
})

test('only lib/bindings.js reads the Wails bindings', () => {
  // docs/V4-CONSOLE.md section 5: bindings.js is the one complete list of what
  // the console asks the service, and console/console_bindings_test.go pins it
  // against the Go side. A hook reading window.go itself would be a binding
  // that list does not show.
  const files = walk(join(root, 'src')).filter(f => /\.(js|jsx)$/.test(f))
  assert.ok(files.length > 20, 'the source walk found almost nothing; the check would pass vacuously')
  const offenders = files
    .filter(f => !f.endsWith(join('lib', 'bindings.js')))
    .filter(f => /window\.go\b/.test(readFileSync(f, 'utf8')))
    .map(f => relative(root, f))
  assert.deepEqual(offenders, [])
})

test('no source file is over 250 lines', () => {
  const big = walk(join(root, 'src'))
    .filter(f => /\.(js|jsx|css)$/.test(f))
    .map(f => [relative(root, f), readFileSync(f, 'utf8').split('\n').length - 1])
    .filter(([f, n]) => n > 250)
  assert.deepEqual(big, [])
})

// The release console is built on Windows, where the filesystem ignores case:
// an extension-less import of ./BackupActions resolved to backupActions.js
// there (Vite tries .js before .jsx) and dev.256 rendered a black window
// (docs/V4-GUI-AUDIT.md 4.11).
test('no two source files differ only in case or extension', () => {
  const files = walk(join(root, 'src')).map(f => relative(root, f))
  assert.ok(files.length > 20, 'the source walk found almost nothing; the check would pass vacuously')
  const seen = new Map()
  const clashes = []
  for (const f of files) {
    const key = f.replace(/\.[^./\\]+$/, '').toLowerCase()
    if (seen.has(key)) clashes.push([seen.get(key), f])
    else seen.set(key, f)
  }
  assert.deepEqual(clashes, [])
})

test('the text extraction reads text and the attributes that carry words', () => {
  assert.equal(textOf('<div title="a &amp; b"><span>x</span> <!-- --> <b>y&#x27;s</b><input placeholder="C:\\Data&#10;D:"/></div>'),
    "[title] a & b\nx\ny's\n[placeholder] C:\\Data\nD:")
})

function walk(dir) {
  return readdirSync(dir, { withFileTypes: true }).flatMap(e =>
    e.isDirectory() ? walk(join(dir, e.name)) : [join(dir, e.name)])
}

// R1 (docs/V4-GUI-AUDIT.md S5): on a managed machine, no screen names the
// backup server, its datastore, the namespace or the backup id. The managed
// fixtures carry all four; none may reach the rendered text.
test('R1: managed screens name no backup server, datastore, namespace or backup id', async () => {
  const { R1_SECRETS } = await import('./fixtures.mjs')
  const managed = cases.filter(c => /\(managed|^LockedView|^Enrolling|^ServiceDown/.test(c[0]) || (c[2] && c[2].managed))
  assert.ok(managed.length >= 5, 'the gate has almost nothing to look at')
  const leaks = []
  for (const c of managed) {
    const { name, html } = await render(c)
    for (const s of R1_SECRETS) if (html.includes(s)) leaks.push(`${name}: ${s}`)
  }
  assert.deepEqual(leaks, [])
})

// S10: "Backups of this computer" draws no backup id and no archive name
// (drive-sata0.img.fidx is "Disk 1").
test('R1: the managed restore screen names no backup id or archive', async () => {
  const c = cases.find(x => x[0] === 'RestoreScreen (managed, a whole-disk backup open)')
  const { text, html } = await render(c)
  for (const s of ['bid-r1', 'img.fidx', 'drive-sata']) assert.ok(!html.includes(s), `${s} reached the restore screen`)
  assert.match(text, /Disk 1/)
  assert.match(text, /C:\\Users\\alice\\Documents/)
})

// S11: the label is "Run ID" and nothing else, in all three languages, and
// "Backup Job ID" is gone from the catalog.
test('the run detail says Run ID', async () => {
  const { default: tr } = await vite.ssrLoadModule('/src/i18n/translations.js')
  for (const lang of ['en', 'fr', 'es']) {
    assert.ok(tr[lang].runId, `${lang} has runId`)
    assert.ok(!JSON.stringify(tr[lang]).match(/Backup Job ID|ID de tâche de sauvegarde|ID de trabajo de copia/i), `${lang} still says Backup Job ID`)
  }
  const { text } = await render(cases.find(x => x[0] === 'RunTile (failed manual, open)'))
  assert.match(text, /Run ID\n7f0c6f9e-1111-4222-8333-444455556666\nCopy/)
})

// Finding 4: an enrolled machine whose storage is not assigned yet shows a
// neutral sentence, never the standalone welcome box.
test('finding 4: storage not assigned yet is neutral, with no welcome box', async () => {
  const c = cases.find(x => x[0] === 'StatusPanelView (managed, storage not assigned yet)')
  const { text } = await render(c)
  assert.match(text, /Backup storage has not been assigned yet/)
  assert.doesNotMatch(text, /Welcome|first PBS server|PBS/)
})

// Proxy clients intentionally store no direct PBS target.
test('proxy storage status is unknown without disclosing destination details', async () => {
  const [name, file, props] = cases.find(x => x[0] === 'StatusPanelView (managed, storage not assigned yet)')
  for (const pbs of [[], [{ id: 'secret-server', host: 'secret-host', datastore: 'secret-datastore', reachable: true }]]) {
    const { text } = await render([name, file, { ...props, conns: { ...props.conns, proxy_mode: true, pbs } }])
    assert.match(text, /Backup storage status is unavailable in proxy mode/)
    assert.doesNotMatch(text, /not been assigned|secret-server|secret-host|secret-datastore|Reachable/)
  }
})

// The seven-day rollup groups by THIS computer's days (3.2): a 22:00 run in
// Chicago belongs to that evening, not to the next UTC day.
test('the day rollup uses local days', async () => {
  const before = process.env.TZ
  process.env.TZ = 'America/Chicago'
  try {
    const { rollupByDay } = await vite.ssrLoadModule('/src/screens/status/statusFormat.js')
    const days = rollupByDay([{ run_id: 'a', started_at: '2026-10-16T03:00:00Z', state: 'done', success: true }])
    assert.equal(days[0].key, '2026-10-15')   // 22:00 on the 15th in Chicago
  } finally {
    if (before === undefined) delete process.env.TZ; else process.env.TZ = before
  }
})

test('the machine context: each state, its tabs, and unknown policy is no restore', async () => {
  const { machineContext, tabsFor } = await vite.ssrLoadModule('/src/lib/context.js')
  const st = (cp, ro = false, up = true) => machineContext({ cpStatus: cp, readOnly: ro, serviceUp: up })
  assert.equal(st({}).state, 'standalone')
  assert.equal(st({ configured: true }).state, 'enrolling')
  assert.equal(st({ configured: true, enrolled: true }).state, 'managed')
  assert.equal(st({ configured: true, enrolled: true }, true).state, 'locked')
  assert.equal(st({}, true).state, 'standalone', 'a standalone machine has no organization to lock it')
  assert.equal(st({ configured: true, enrolled: true }, false, false).state, 'service-down')
  assert.deepEqual(tabsFor(st({ configured: true, enrolled: true })), ['status', 'backup', 'about'], 'policy unknown: no Restore')
  assert.deepEqual(tabsFor(st({ configured: true, enrolled: true, policy_known: true, policy_file_restore: true })), ['status', 'backup', 'restore', 'about'])
  assert.deepEqual(tabsFor(st({})), ['status', 'backup', 'restore', 'setup', 'about'])
})


// S12: the storage panel is words only. A managed machine's administrator
// approves its disks on the server, and the panel never links there (3.10).
test('S12: the storage panel draws no link and no checkbox on a managed machine', async () => {
  for (const name of ['StorageIdentityPanel (awaiting, managed)', 'StorageIdentityPanel (error, fr)']) {
    const { html } = await render(cases.find(x => x[0] === name))
    assert.doesNotMatch(html, /<a[\s>]|href=|dashboard|nimbus\.example\.com/i, name)
    assert.doesNotMatch(html, /type="checkbox"/, name)
  }
  const { html } = await render(cases.find(x => x[0] === 'StorageIdentityPanel (awaiting, standalone)'))
  assert.match(html, /type="checkbox"/)
})

test('S12: the About tab shows the build beside the version, and only when it has one', async () => {
  const withBuild = await render(cases.find(x => x[0] === 'AboutScreen (with build)'))
  assert.match(withBuild.text, /Version 1\.01\.03 · Build a1b2c3d/)
  const without = await render(cases.find(x => x[0] === 'AboutScreen'))
  assert.doesNotMatch(without.text, /Build/)
})

// P4: Elevate permissions is hidden, not disabled, once the window is elevated
// or before the service has said who it is (rule 10).
test('P4: the Elevate button is hidden when elevated or not yet known, and says what changes', async () => {
  const name = (n) => cases.find(x => x[0] === n)
  const shown = await render(name('ElevateButton (not elevated)'))
  assert.match(shown.text, /Elevate permissions/)
  assert.match(shown.text, /Browsing shows the files your account can read/)
  assert.doesNotMatch(shown.html, /disabled/)
  // Hidden cases render nothing, so they are not snapshot cases (those must
  // render something): drawn here with the same props.
  for (const [n, elevation] of [['elevated', { known: true, elevated: true }], ['not known yet', { known: false, elevated: false }]]) {
    const hidden = await render([n, '/src/components/ElevateButton.jsx', { elevation, tab: 'restore', onElevate: () => {} }])
    assert.equal(hidden.text.trim(), '', n)
    assert.equal(hidden.html, '', n)
  }
  const fr = await render(name('ElevateButton (settings line, fr)'))
  assert.match(fr.text, /Élever les permissions/)
})

test('P4: the binding the button calls is only reached from its handler, never on tab entry', async () => {
  const { readFileSync } = await import('node:fs')
  const hook = readFileSync(new URL('../src/hooks/useElevation.js', import.meta.url), 'utf8')
  assert.doesNotMatch(hook.split('useEffect')[1].split('return () =>')[0], /Elevate\(/, 'the mount effect must not elevate')
  const app = readFileSync(new URL('../src/App.jsx', import.meta.url), 'utf8')
  assert.equal((app.match(/elevation\.elevate\(/g) || []).length, 1, 'elevate() is called from onElevate only')
})
