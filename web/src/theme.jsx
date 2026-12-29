import React, { createContext, useCallback, useContext, useEffect, useMemo, useState } from 'react'
import { Theme as AstryxTheme } from '@astryxdesign/core/theme'
import { themes, defaultThemeSlug } from './astryx-themes.js'

export const THEME_PREF = { SYSTEM: 'system', LIGHT: 'light', DARK: 'dark' }
const STORAGE_KEY = 'vxm.theme'

const ThemeCtx = createContext({
  pref: 'system',
  resolved: 'dark',
  setPref: () => {},
})

export const useTheme = () => useContext(ThemeCtx)

export function readThemePref() {
  try {
    const saved = localStorage.getItem(STORAGE_KEY)
    if (saved && Object.values(THEME_PREF).includes(saved)) return saved
  } catch { /* storage blocked */ }
  return THEME_PREF.SYSTEM
}

export function resolveTheme(pref) {
  if (pref === THEME_PREF.LIGHT || pref === THEME_PREF.DARK) return pref
  if (typeof window === 'undefined' || !window.matchMedia) return THEME_PREF.DARK
  return window.matchMedia('(prefers-color-scheme: light)').matches
    ? THEME_PREF.LIGHT
    : THEME_PREF.DARK
}

/** Paint the resolved palette on <html>. Mirrors the inline bootstrap in index.html. */
export function applyTheme(pref) {
  if (typeof document === 'undefined') return
  const resolved = resolveTheme(pref)
  const root = document.documentElement
  root.dataset.theme = resolved
  root.dataset.themePref = pref
  root.style.colorScheme = resolved
}

export function ThemeProvider({ children }) {
  const [pref, setPrefState] = useState(readThemePref)
  const [resolved, setResolved] = useState(() => resolveTheme(readThemePref()))

  const setPref = useCallback(next => {
    if (!Object.values(THEME_PREF).includes(next)) return
    setPrefState(next)
    try { localStorage.setItem(STORAGE_KEY, next) } catch { /* storage blocked */ }
    const r = resolveTheme(next)
    applyTheme(next)
    setResolved(r)
  }, [])

  /* follow the OS while the preference is "system" */
  useEffect(() => {
    if (pref !== THEME_PREF.SYSTEM || typeof window === 'undefined' || !window.matchMedia) return
    const mq = window.matchMedia('(prefers-color-scheme: light)')
    const onChange = () => {
      const r = resolveTheme(THEME_PREF.SYSTEM)
      applyTheme(THEME_PREF.SYSTEM)
      setResolved(r)
    }
    mq.addEventListener('change', onChange)
    return () => mq.removeEventListener('change', onChange)
  }, [pref])

  useEffect(() => { applyTheme(pref) }, [pref])

  const value = useMemo(() => ({ pref, resolved, setPref }), [pref, resolved, setPref])
  return (
    <ThemeCtx.Provider value={value}>
      <AstryxTheme theme={themes[defaultThemeSlug]} mode={pref}>
        {children}
      </AstryxTheme>
    </ThemeCtx.Provider>
  )
}
