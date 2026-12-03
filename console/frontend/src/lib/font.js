// The window's face (docs/V4-GUI-AUDIT.md 4.10): Inter by default, or
// "Easy-read" (OpenDyslexic). Stored under nimbus.font; index.html's pre-paint
// script applies the same attribute before the first paint.

export const FONT_KEY = 'nimbus.font'

// The face, applied as html[data-font] (index.css), as index.html's pre-paint
// script does on load. 'default' is Inter and removes the attribute.
export function applyFont(font) {
  const root = document.documentElement
  if (font === 'easyread') root.setAttribute('data-font', 'easyread')
  else root.removeAttribute('data-font')
}

export function storedFont() {
  try { return localStorage.getItem(FONT_KEY) === 'easyread' ? 'easyread' : 'default' } catch (e) { return 'default' }
}

export function saveFont(font) {
  try {
    if (font === 'easyread') localStorage.setItem(FONT_KEY, 'easyread')
    else localStorage.removeItem(FONT_KEY)
  } catch (e) { /* not stored; still applied for this session */ }
  applyFont(font)
}
