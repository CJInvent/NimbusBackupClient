#!/usr/bin/env node
/*
 * i18n-audit.mjs — finds user-visible text that bypasses the t() catalog.
 *
 * "Any place text appears in the GUI in any way": that is
 *   1. JSX text nodes:        <div>Hardcoded words</div>
 *   2. user-facing attributes: title="...", placeholder="...", aria-label="..."
 *   3. notices:                notify.error('Literal ...')
 *
 *   4. a dead fallback:       t('key') || 'literal'   (the key exists in all
 *                             three catalogs, so the literal never shows,
 *                             and it hides a missing key if one ever is)
 *   5. a non-ASCII letter in a string literal in any .js/.jsx file but the
 *      catalog: words in a language belong in translations.js
 *      (docs/V4-GUI-AUDIT.md 4.9, S4). A line may opt out only with a
 *      `i18n-ok:` comment saying why (the language menu's endonyms).
 *   6. the retired status helper: showStatus( (S7 replaced it with
 *      useNotices; a call means the old timer-driven line came back)
 *   7. a native dialog: window.confirm / alert / prompt, or a bare
 *      confirm( / alert( / prompt( call. The window asks with its own
 *      Dialog (hooks/useDialog), which is styled, translated and cannot
 *      block WebView2 (docs/V4-GUI-AUDIT.md 4.3, S7).
 *   8. an emoji outside src/lib/symbols.js, comments included: a glyph is a
 *      symbol for data, drawn through <Sym>, never decoration (4.5, S7).
 *
 * Anything matching 1-3 with 2+ letters that is NOT a t('key') call, an
 * icon/emoji, a number, or a unit gets reported with file:line. Exit code 1
 * on findings so CI can enforce it. The allowlist below is for strings that
 * are genuinely language-neutral (units, product names, separators) — every
 * entry must justify itself.
 *
 * Run:  node scripts/i18n-audit.mjs        (from console/frontend)
 */
import { readFileSync, readdirSync } from 'node:fs';
import { join, resolve, sep } from 'node:path';
import { fileURLToPath } from 'node:url';

// EVERY component that renders user-visible text: every .jsx under src/,
// found rather than listed. The list this replaces named src/PathPicker.jsx
// after the file had moved to src/components/, and the loop skipped a missing
// file silently, so nothing under components/ (the storage panel included)
// had been audited (found 2026-09-27, beta fixes F-32).
const srcUnder = (dir) => readdirSync(dir, { withFileTypes: true }).flatMap((e) =>
  e.isDirectory() ? srcUnder(join(dir, e.name)) : /\.(jsx|js)$/.test(e.name) ? [join(dir, e.name)] : []);
// .jsx for rules 1-3 (text a component renders); .js as well for 4 and 5.
// The catalog itself is where words in a language belong.
const ROOT = resolve(fileURLToPath(new URL('..', import.meta.url)));
const FILES = srcUnder(join(ROOT, 'src')).filter((f) => !f.endsWith(join('i18n', 'translations.js')) && !f.includes(join('i18n', 'catalog') + sep)).sort();

// Language-neutral by nature. Keep SHORT and honest.
const ALLOW = [
  /^[\s\d.,:;/·×%()+\-–—=<>≥≤~^'"|&#!?…]*$/u,      // punctuation/numbers only
  /^[\p{Emoji}\p{Symbol}\s]*$/u,                     // icons
  /^(B|KB|MB|GB|TB|Mbps|MB\/s|KB\/s|ms|s|m|h)$/,     // units
  /^(PBS|VSS|NTFS|FAT32|exFAT|ReFS|BitLocker|ZIP|ADS|API|ID|URL|GUI|SSD|HDD|C:|D:)$/, // proper nouns/tech
  /^Nimbus( Backup| Control)?$/,                      // brand
  /^[a-z0-9.-]+\.(com|net|org|local)$/,               // hostnames (branding footer)
  /^v?\d+(\.\d+)*$/,                                  // versions
  // FORMAT EXAMPLES in placeholders — they demonstrate shape, not language:
  /^https?:\/\//,                                     // URL examples
  /[\\]|&#10;/,                                       // path examples / multiline path lists
  /^[a-z0-9!@_.:\-]+$/,                                // token/id/namespace examples (no spaces, lowercase)
  /^AA:BB:/,                                           // fingerprint format example
];

// Code fragments the naive >text< regex can catch when a JSX expression
// spans lines; these are not user-visible text.
const CODE_HINTS = /&&|=>|\bprev\b|\breturn\b|===/;

const isAllowed = (txt) => {
  let t = txt.trim();
  // Words arriving via interpolation (${err}, ${t('key')}) are not literals —
  // strip interpolations and judge only what remains hardcoded.
  t = t.replace(/\$\{[^}]*\}/g, '').trim();
  if (t.length < 2) return true;
  if (!/\p{Letter}{2,}/u.test(t)) return true;        // needs 2+ letters to be "text"
  if (CODE_HINTS.test(t)) return true;                 // leaked code fragment, not UI text
  return ALLOW.some((re) => re.test(t));
};

const FALLBACK = /\bt\(\s*['"`][^'"`]+['"`]\s*\)\s*\|\|\s*['"`]/;
// A string literal ('...', "..." or `...`) holding a non-ASCII LETTER.
// Emoji and symbols are S7's (the symbols module); letters are language.
const LITERAL = /(['"`])((?:\\.|(?!\1)[^\\])*)\1/g;
const NON_ASCII_LETTER = /[^\x00-\x7F]/u;

// window.confirm(...), or confirm( alert( prompt( not called as a method or
// declared as a name of our own.
const NATIVE_DIALOG = /\bwindow\.(confirm|alert|prompt)\b|(^|[^.\w$])(confirm|alert|prompt)\s*\(/;
const EMOJI = /\p{Extended_Pictographic}/u;

/** Findings for one file's source: [{line, kind, text}]. */
export function auditSource(src, name) {
  const out = [];
  const jsx = name.endsWith('.jsx');
  const symbolsFile = name.replace(/\\/g, '/').endsWith('lib/symbols.js');
  src.split('\n').forEach((line, i) => {
    const report = (kind, text) => out.push({ line: i + 1, kind, text: text.trim().slice(0, 80) });
    if (jsx) {
      // 1) JSX text nodes: content between a closing '>' and an opening '<'
      //    on the same line, not inside {expressions}.
      for (const m of line.matchAll(/>([^<>{}]+)</g)) {
        if (!isAllowed(m[1])) report('jsx-text', m[1]);
      }
      // 2) user-facing string attributes with literal values.
      for (const m of line.matchAll(/\b(title|placeholder|aria-label|alt)=["']([^"']+)["']/g)) {
        if (!isAllowed(m[2])) report(`attr:${m[1]}`, m[2]);
      }
    }
    // 3) a notice with a literal that contains words.
    for (const m of line.matchAll(/\bnotify\.\w+\(\s*['"`]([^'"`]+)['"`]/g)) {
      if (!isAllowed(m[1])) report('notify', m[1]);
    }
    // 6) the retired status helper, and 7) a native dialog: code only (a
    // comment may name what it replaced).
    const code = !/^\s*(\/\/|\*|\/\*)/.test(line);
    if (code && /\bshowStatus\s*\(/.test(line)) report('showStatus', line);
    if (code && NATIVE_DIALOG.test(line)) report('native-dialog', line);
    // 8) an emoji outside the symbols module.
    if (!symbolsFile && EMOJI.test(line.replace(/[©®™]/g, ''))) report('emoji', line);
    // 4) a dead fallback after t().
    if (FALLBACK.test(line)) report('fallback', line);
    // 5) a word in a language outside the catalog.
    if (!/i18n-ok:/.test(line) && !/^\s*(\/\/|\*|\/\*)/.test(line)) {
      for (const m of line.matchAll(LITERAL)) {
        if ([...m[2]].some((ch) => NON_ASCII_LETTER.test(ch) && /\p{Letter}/u.test(ch))) report('non-ascii', m[0]);
      }
    }
  });
  return out;
}

if (process.argv[1] && resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  let findings = 0;
  for (const file of FILES) {
    const src = readFileSync(file, 'utf8'); // a file that cannot be read fails the audit
    for (const f of auditSource(src, file)) {
      findings++;
      console.log(`${file.slice(ROOT.length + 1)}:${f.line}  [${f.kind}]  ${f.text}`);
    }
  }
  if (findings) {
    console.error(`\n${findings} finding(s): route text through t(), drop dead fallbacks, keep words in the catalog.`);
    process.exit(1);
  }
  console.log(`i18n audit clean: every user-visible string in ${FILES.length} files goes through t().`);
}
