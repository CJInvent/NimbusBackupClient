import { createContext, useContext, useState, useEffect } from 'react'
import translations from './translations'
import { SetTrayLanguage } from '../lib/bindings'

const I18nContext = createContext()

export function I18nProvider({ children }) {
  const [language, setLanguage] = useState(() => {
    // Load from localStorage or default to French
    return localStorage.getItem('language') || 'fr'
  })

  useEffect(() => {
    localStorage.setItem('language', language)
    // Keep the Windows system-tray menu in the same language as the GUI.
    // Guarded: bindings are absent in a plain-browser dev session.
    try {
      if (SetTrayLanguage) SetTrayLanguage(language)
    } catch (e) { /* tray unavailable — non-Windows or no binding */ }
  }, [language])

  // t('key', { name: value }) fills {name} placeholders; without params the
  // string comes back as stored (callers that .replace() still work).
  const t = (key, params) => {
    const s = lookup(key)
    if (!params || typeof s !== 'string') return s
    return s.replace(/\{([a-zA-Z_]+)\}/g, (m, k) => (k in params ? String(params[k]) : m))
  }

  const lookup = (key) => {
    const keys = key.split('.')
    let value = translations[language]

    for (const k of keys) {
      if (value && typeof value === 'object') {
        value = value[k]
      } else {
        return key // Return key if translation not found
      }
    }

    return value || key
  }

  return (
    <I18nContext.Provider value={{ language, setLanguage, t }}>
      {children}
    </I18nContext.Provider>
  )
}

export function useTranslation() {
  const context = useContext(I18nContext)
  if (!context) {
    throw new Error('useTranslation must be used within I18nProvider')
  }
  return context
}
