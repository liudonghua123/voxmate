import React from 'react'
import { Desktop, Moon, Sun, Translate } from '@phosphor-icons/react'
import Menu from './Menu.jsx'
import { useI18n } from '../i18n/index.jsx'
import { THEME_PREF, useTheme } from '../theme.jsx'

const THEME_ICON = {
  [THEME_PREF.SYSTEM]: <Desktop size={17} />,
  [THEME_PREF.LIGHT]: <Sun size={17} />,
  [THEME_PREF.DARK]: <Moon size={17} />,
}

/** Theme + language switchers. Drop them anywhere in the chrome. */
export default function SettingsBar({ compact = false }) {
  const { t, locale, setLocale, locales } = useI18n()
  const { pref, setPref } = useTheme()

  const themeItems = [
    { value: THEME_PREF.SYSTEM, label: t('theme.system'), icon: <Desktop size={15} /> },
    { value: THEME_PREF.LIGHT, label: t('theme.light'), icon: <Sun size={15} /> },
    { value: THEME_PREF.DARK, label: t('theme.dark'), icon: <Moon size={15} /> },
  ].map(it => ({ ...it, checked: pref === it.value, onSelect: () => setPref(it.value) }))

  const langItems = locales.map(l => ({
    value: l.value,
    label: l.label,
    icon: <Translate size={15} />,
    checked: locale === l.value,
    onSelect: () => setLocale(l.value),
  }))

  return (
    <div className="settings-bar">
      <Menu
        label={t('theme.label')}
        title={`${t('theme.label')} · ${t(`theme.${pref}`)}`}
        trigger={THEME_ICON[pref] || <Desktop size={17} />}
        items={themeItems}
      />
      <Menu
        label={t('lang.label')}
        title={`${t('lang.label')} · ${locale === 'zh' ? '中文' : 'English'}`}
        trigger={compact ? <Translate size={17} /> : (<><Translate size={17} /><span className="lang-tag">{locale === 'zh' ? '中' : 'EN'}</span></>)}
        items={langItems}
      />
    </div>
  )
}
