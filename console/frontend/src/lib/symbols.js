// The whole set of emoji the console may draw (docs/V4-GUI-AUDIT.md 4.5): a
// glyph is a symbol for DATA, never decoration, and each carries a text
// label for screen readers. Anything not here is not drawn: buttons, tabs,
// headings, hint boxes, labels and menu items carry words. The i18n audit
// rejects an emoji outside this file.
export const SYMBOLS = {
  // Metrics: the progress card and the status page's live run.
  speed: { glyph: '⚡', label: 'symSpeed' },
  elapsed: { glyph: '⏰', label: 'symElapsed' },
  remaining: { glyph: '⏱️', label: 'symRemaining' },
  data: { glyph: '📦', label: 'symData' },
  chunks: { glyph: '🧩', label: 'symChunks' },
  folder: { glyph: '📁', label: 'symFolder' },
  phase: { glyph: '🔄', label: 'symPhase' },
  // States: one per state, for a run's result and a notice.
  success: { glyph: '✅', label: 'symSuccess' },
  failure: { glyph: '❌', label: 'symFailure' },
  warning: { glyph: '⚠️', label: 'symWarning' },
  running: { glyph: '⏳', label: 'symRunning' },
  // Entry types in a backup's listing: data too.
  file: { glyph: '📄', label: 'symFile' },
  disk: { glyph: '💿', label: 'symDisk' },
  // Windows' own mark for an action that asks for administrator permission.
  shield: { glyph: '🛡️', label: 'symShield' },
}
