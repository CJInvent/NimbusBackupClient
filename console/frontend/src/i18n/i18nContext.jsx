import { createContext, useContext, useState, useEffect } from 'react'
import translations from './translations'
import { SetTrayLanguage } from '../lib/bindings'

const I18nContext = createContext()

export const LANGUAGES = ['en', 'fr', 'es']

// The window's first language: a stored choice if it is one we have, else
// the system's (its first two letters), else English.
export function initialLanguage(stored, system) {
  if (LANGUAGES.includes(stored)) return stored
  const sys = String(system || '').slice(0, 2).toLowerCase()
  return LANGUAGES.includes(sys) ? sys : 'en'
}

export function I18nProvider({ children }) {
  // The language chosen before, else this computer's (Windows hands its
  // display language to WebView2 as navigator.language), else English. The
  // fork defaulted every new install to French.
  const [language, setLanguage] = useState(() => initialLanguage(
    (() => { try { return localStorage.getItem('language') } catch (e) { return null } })(),
    typeof navigator !== 'undefined' ? navigator.language : '',
  ))

  useEffect(() => {
    try { localStorage.setItem('language', language) } catch (e) { /* storage unavailable */ }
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
