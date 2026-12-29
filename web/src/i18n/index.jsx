import React, { createContext, useCallback, useContext, useEffect, useMemo, useState } from 'react'
import { messages, LOCALES } from './messages.js'

const I18nCtx = createContext({
  locale: 'en',
  t: (k) => k,
  setLocale: () => {},
  dateLocale: 'en-US',
})

export const useI18n = () => useContext(I18nCtx)

const STORAGE_KEY = 'vxm.locale'

/** First visit: follow the browser, otherwise fall back to English. */
function detectLocale() {
  try {
    const saved = localStorage.getItem(STORAGE_KEY)
    if (saved && messages[saved]) return saved
  } catch { /* storage blocked */ }
  const nav = typeof navigator !== 'undefined' ? (navigator.language || '') : ''
  if (/^zh/i.test(nav)) return 'zh'
  return 'en'
}

function interpolate(str, vars) {
  if (!vars) return str
  return Object.entries(vars).reduce(
    (acc, [k, v]) => acc.replaceAll(`{${k}}`, String(v)),
    str,
  )
}

export function I18nProvider({ children }) {
  const [locale, setLocaleState] = useState(detectLocale)

  const setLocale = useCallback(next => {
    if (!messages[next]) return
    setLocaleState(next)
    try { localStorage.setItem(STORAGE_KEY, next) } catch { /* storage blocked */ }
  }, [])

  useEffect(() => {
    const meta = LOCALES.find(l => l.value === locale) || LOCALES[0]
    document.documentElement.lang = meta.htmlLang
  }, [locale])

  const value = useMemo(() => {
    const dict = messages[locale] || messages.en
    const meta = LOCALES.find(l => l.value === locale) || LOCALES[0]
    const t = (key, vars) => {
      const raw = dict[key] ?? messages.en[key] ?? key
      return interpolate(raw, vars)
    }
    return {
      locale,
      setLocale,
      t,
      dateLocale: meta.dateLocale,
      locales: LOCALES,
    }
  }, [locale, setLocale])

  return <I18nCtx.Provider value={value}>{children}</I18nCtx.Provider>
}
