import React, { useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { PlugsConnected, WarningCircle } from '@phosphor-icons/react'
import { login } from '../api.js'
import { useI18n } from '../i18n/index.jsx'
import SettingsBar from '../components/SettingsBar.jsx'

export default function Login() {
  const [email, setEmail] = useState('ops@qingyou.dev')
  const [password, setPassword] = useState('admin123')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const nav = useNavigate()
  const { t } = useI18n()

  async function submit(e) {
    e.preventDefault()
    setError('')
    if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email)) {
      setError(t('login.invalidEmail'))
      return
    }
    if (password.length < 6) {
      setError(t('login.shortPassword'))
      return
    }
    setBusy(true)
    try {
      await login(email, password)
      nav('/')
    } catch {
      setError(t('login.badCredentials'))
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="auth">
      <div className="auth-settings"><SettingsBar compact /></div>
      <form className="auth-card" onSubmit={submit} noValidate>
        <div className="auth-mark"><PlugsConnected size={20} weight="fill" /></div>
        <h1 className="auth-title">{t('login.title')}</h1>
        <p className="auth-sub">{t('login.subtitle')}</p>

        {error && (
          <div className="notice notice-bad" style={{ marginBottom: 16 }} role="alert">
            <WarningCircle size={16} weight="fill" />
            {error}
          </div>
        )}

        <div className="field">
          <label htmlFor="email">{t('login.email')}</label>
          <input id="email" className={`input${error ? ' input-invalid' : ''}`} type="email"
            autoComplete="username" value={email}
            onChange={e => setEmail(e.target.value)} placeholder="ops@qingyou.dev" />
        </div>

        <div className="field">
          <label htmlFor="password">{t('login.password')}</label>
          <input id="password" className={`input${error ? ' input-invalid' : ''}`} type="password"
            autoComplete="current-password" value={password}
            onChange={e => setPassword(e.target.value)} />
        </div>

        <button className="btn btn-primary" style={{ width: '100%' }} disabled={busy}>
          {busy ? t('login.busy') : t('login.submit')}
        </button>

        <p className="dim" style={{ marginTop: 16, fontSize: 13 }}>
          {t('login.demo')}
        </p>
      </form>
    </div>
  )
}
