import { useEffect, useMemo } from 'react'
import { brandOf, accentText, NEUTRAL_NAME } from '../lib/brand'

// One stylesheet, built through the CSSOM: the MSP's accent becomes the
// DEFAULT accent, so it applies only while the person has not picked one of
// their own in the header (which sets data-accent and wins).
let sheet = null
function setDefaultAccent(accent) {
  if (typeof document === 'undefined' || !('adoptedStyleSheets' in document)) return
  if (!sheet) {
    sheet = new CSSStyleSheet()
    document.adoptedStyleSheets = [...document.adoptedStyleSheets, sheet]
  }
  sheet.replaceSync(accent
    ? `:root:not([data-accent]) { --nc-accent: ${accent}; --nc-accent-text: ${accentText(accent)}; }`
    : '')
}

// The branding as the whole window uses it: the default accent and the
// window title. Nothing here is a style attribute or a second source.
export default function useBrand(cpStatus) {
  const brand = useMemo(() => brandOf(cpStatus), [cpStatus])
  useEffect(() => {
    setDefaultAccent(brand.accent)
    document.title = brand.name || NEUTRAL_NAME
    if (window.runtime && typeof window.runtime.WindowSetTitle === 'function') {
      window.runtime.WindowSetTitle(brand.name || NEUTRAL_NAME)
    }
  }, [brand.accent, brand.name])
  return brand
}
