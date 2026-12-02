// The logo, or the neutral built-in mark when there is none (a plain shield;
// never fetched from anywhere).
export default function BrandMark({ brand, size = 32 }) {
  if (brand && brand.logo) {
    return <img className="brand-mark" src={brand.logo} alt="" height={size} />
  }
  return (
    <svg className="brand-mark" width={size} height={size} viewBox="0 0 32 32" aria-hidden="true">
      <path d="M16 3 L27 7 V15 C27 22 22 27 16 29 C10 27 5 22 5 15 V7 Z" fill="var(--nc-accent)" />
      <path d="M11 16 L15 20 L22 12" fill="none" stroke="var(--nc-accent-text)" strokeWidth="2.5" strokeLinecap="round" strokeLinejoin="round" />
    </svg>
  )
}
