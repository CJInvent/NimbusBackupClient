// Who this console speaks for (docs/V4-GUI-AUDIT.md 2 and 4.12).
//
// A managed machine shows its MSP's branding, sent by the control server at
// check-in and cached by the service: the product name, a logo (a data URL,
// never a third-party fetch), an accent and a support contact. Standalone,
// enrolling and service-down show the neutral built-in name and mark with no
// contact. An empty field is not drawn.
export const NEUTRAL_NAME = 'Nimbus Backup'

// The control server's own default accent, which it sends for an install that
// never set branding (NimbusControl BrandingController::DEFAULT_ACCENT). It is
// not an MSP's choice, so it does not replace the theme's own defaults:
// #e57000 in light, #d97a28 in dark. Every other #rrggbb is the MSP's accent,
// the old blue #3d7dd8 included: NimbusControl migration 072 moved every
// install that never chose it to #e57000, so a saved #3d7dd8 was chosen. The
// portal (layout.php, theme.js) and the recovery media (server.Accent) treat
// it the same way.
export const SERVER_DEFAULT_ACCENT = '#e57000'

// The built-in default accent (the light theme's --nc-accent).
export const DEFAULT_ACCENT = '#e57000'

// The MSP's accent as #rrggbb in lower case, or '' for none: not a valid
// #rrggbb, or the server's default.
export function brandAccent(v) {
  if (typeof v !== 'string' || !/^#[0-9a-f]{6}$/i.test(v)) return ''
  const a = v.toLowerCase()
  return a === SERVER_DEFAULT_ACCENT ? '' : a
}

export function brandOf(cpStatus) {
  const b = (cpStatus && cpStatus.branding) || {}
  return {
    name: b.product_name || NEUTRAL_NAME,
    org: b.organization_name || '',
    logo: typeof b.logo === 'string' && b.logo.startsWith('data:image/') ? b.logo : '',
    accent: brandAccent(b.accent),
    email: b.support_email || '',
    phone: b.support_phone || '',
    url: /^https:\/\//i.test(b.support_url || '') ? b.support_url : '',
  }
}

// The color of the default swatch in the header: the default actually in
// force, the MSP's accent when there is one, else the built-in orange. The
// portal's swatch does the same (NimbusControl theme.js, brand || '#e57000').
export function defaultSwatchColor(brand) {
  return brandAccent(brand && brand.accent) || DEFAULT_ACCENT
}

// Text on the accent: black or white, whichever reads (WCAG relative
// luminance), so an MSP's pale accent does not leave white-on-yellow buttons.
export function accentText(hex) {
  const c = [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16) / 255)
    .map((v) => (v <= 0.03928 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4))
  const L = 0.2126 * c[0] + 0.7152 * c[1] + 0.0722 * c[2]
  return L > 0.4 ? '#111111' : '#ffffff'
}
