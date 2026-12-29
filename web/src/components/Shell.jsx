import React, { useEffect, useState } from 'react'
import { NavLink, useLocation } from 'react-router-dom'
import {
  Broadcast, Cpu, DeviceMobile, DownloadSimple, Gauge, List, PlugsConnected, Robot, Wrench, X,
} from '@phosphor-icons/react'
import { useI18n } from '../i18n/index.jsx'
import SettingsBar from './SettingsBar.jsx'

const LINKS = [
  { to: '/', key: 'nav.dashboard', icon: <Gauge size={17} /> },
  { to: '/devices', key: 'nav.devices', icon: <DeviceMobile size={17} /> },
  { to: '/agents', key: 'nav.agents', icon: <Robot size={17} /> },
  { to: '/tools', key: 'nav.tools', icon: <Wrench size={17} /> },
  { to: '/push', key: 'nav.push', icon: <Broadcast size={17} /> },
  { to: '/firmware', key: 'nav.firmware', icon: <DownloadSimple size={17} /> },
  { to: '/simulator', key: 'nav.simulator', icon: <Cpu size={17} /> },
]

export default function Shell({ children, tenant, user, onLogout }) {
  const [menuOpen, setMenuOpen] = React.useState(false)
  const location = useLocation()
  const { t } = useI18n()

  useEffect(() => { setMenuOpen(false) }, [location.pathname])

  return (
    <div className="shell">
      <a className="skip-link" href="#main">{t('shell.skip')}</a>

      <header className="topbar">
        <div className="topbar-inner">
          <div className="brand">
            <span className="brand-mark"><PlugsConnected size={18} weight="fill" /></span>
            VoxMate
          </div>

          <nav className="nav" aria-label={t('shell.mainNav')}>
            {LINKS.map(l => (
              <NavLink key={l.to} to={l.to} end={l.to === '/'}
                className={({ isActive }) => `nav-item${isActive ? ' active' : ''}`}>
                {l.icon}
                {t(l.key)}
              </NavLink>
            ))}
          </nav>

          <div className="topbar-right">
            <SettingsBar />
            {tenant && (
              <span className="tenant-chip" title={t('shell.tenant', { slug: tenant.slug })}>
                {tenant.name}
              </span>
            )}
            <span className="avatar" title={user?.email}>{initials(user?.email)}</span>
            <button className="btn btn-ghost btn-sm" onClick={onLogout}>{t('shell.logout')}</button>
            <button className="btn btn-ghost btn-sm menu-btn"
              onClick={() => setMenuOpen(v => !v)} aria-label={t('shell.menu')} aria-expanded={menuOpen}>
              {menuOpen ? <X size={18} /> : <List size={18} />}
            </button>
          </div>
        </div>
      </header>

      {menuOpen && (
        <div className="scrim" onClick={() => setMenuOpen(false)}>
          <nav
            className="panel"
            style={{ left: 0, right: 'auto', width: 'min(300px, 82vw)', borderRight: '1px solid var(--line)', borderLeft: 'none' }}
            onClick={e => e.stopPropagation()}
            aria-label={t('shell.navTitle')}
          >
            <div className="panel-head">
              <div>
                <div className="panel-title">{t('shell.navTitle')}</div>
                {tenant && (
                  <div className="card-note" style={{ marginTop: 4 }}>
                    {t('shell.tenant', { slug: tenant.slug })} · {tenant.name}
                  </div>
                )}
              </div>
              <button className="btn btn-ghost btn-sm" onClick={() => setMenuOpen(false)} aria-label={t('shell.close')}>
                <X size={16} />
              </button>
            </div>
            <div className="stack" style={{ gap: 4 }}>
              {LINKS.map((l, i) => (
                <NavLink key={l.to} to={l.to} end={l.to === '/'}
                  style={{
                    display: 'flex', alignItems: 'center', gap: 10, minHeight: 44,
                    padding: '0 12px', borderRadius: 8, textDecoration: 'none',
                    color: 'var(--text-2)', fontWeight: 500,
                    animation: `slide-in var(--slow) var(--ease) ${i * 40}ms both`,
                  }}
                  className={({ isActive }) => (isActive ? 'active' : '')}
                >
                  {l.icon}{t(l.key)}
                </NavLink>
              ))}
            </div>
          </nav>
        </div>
      )}

      <main className="page" id="main">
        <div className="container">{children}</div>
      </main>

      <footer className="footer">
        <div className="container footer-inner">
          <span>{t('shell.footerServer')}</span>
          <span className="row" style={{ gap: 16 }}>
            <span>{t('shell.footerProtocol')}</span>
            <span>{t('shell.footerLicense')}</span>
          </span>
        </div>
      </footer>
    </div>
  )
}

function initials(email = '') {
  const name = email.split('@')[0] || 'U'
  return name.slice(0, 2).toUpperCase()
}
