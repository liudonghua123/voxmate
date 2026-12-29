import React, { useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { Broadcast, DeviceMobile, Robot, TerminalWindow, Wrench } from '@phosphor-icons/react'
import { api } from '../api.js'
import { useApp } from '../App.jsx'
import { useI18n } from '../i18n/index.jsx'
import { CopyRow, Skeleton, Stat } from '../components/ui.jsx'

export default function Dashboard() {
  const { tenant } = useApp()
  const { t } = useI18n()
  const [stats, setStats] = useState(null)

  useEffect(() => {
    let alive = true
    const pull = () => api('/stats').then(s => alive && setStats(s)).catch(() => {})
    pull()
    const timer = setInterval(pull, 8000)
    return () => { alive = false; clearInterval(timer) }
  }, [])

  const origin = window.location.origin
  return (
    <>
      <div className="page-head">
        <div>
          <h1 className="page-title">{t('dash.title')}</h1>
          <p className="page-sub">
            {tenant ? t('dash.subTenant', { name: tenant.name, slug: tenant.slug }) : t('dash.subLoading')}
             · {t('dash.subTail')}
          </p>
        </div>
        <Link className="btn btn-primary" to="/devices">
          <DeviceMobile size={16} />{t('dash.manageDevices')}
        </Link>
      </div>

      <div className="stat-grid">
        {!stats ? (
          Array.from({ length: 5 }).map((_, i) => (
            <div className="stat" key={i}>
              <Skeleton h={14} w="52%" />
              <Skeleton h={34} w="38%" style={{ marginTop: 10 }} />
            </div>
          ))
        ) : (
          <>
            <Stat label={t('dash.statDevices')} value={stats.devices} unit={t('dash.unitDevices')} icon={<DeviceMobile size={14} />} />
            <Stat label={t('dash.statOnline')} value={stats.online} unit={t('dash.unitOnline')} icon={<TerminalWindow size={14} />} />
            <Stat label={t('dash.statAgents')} value={stats.agents} unit={t('dash.unitAgents')} icon={<Robot size={14} />} />
            <Stat label={t('dash.statTools')} value={stats.tools} unit={t('dash.unitTools')} icon={<Wrench size={14} />} />
            <Stat label={t('dash.statPushes')} value={stats.pushes} unit={t('dash.unitPushes')} icon={<Broadcast size={14} />} />
          </>
        )}
      </div>

      <div className="two-col">
        <section className="card">
          <div className="card-head">
            <h2 className="card-title">{t('dash.connTitle')}</h2>
            <span className="card-note">{t('dash.connNote')}</span>
          </div>
          <div className="stack" style={{ gap: 16 }}>
            <div>
              <div className="card-note" style={{ marginBottom: 6 }}>{t('dash.otaLabel')}</div>
              <CopyRow value={`POST ${origin}/xiaozhi/ota/`} />
            </div>
            <div>
              <div className="card-note" style={{ marginBottom: 6 }}>{t('dash.wsLabel')}</div>
              <CopyRow value={`${origin.replace(/^http/, 'ws')}/xiaozhi/v1/`} />
            </div>
            <div>
              <div className="card-note" style={{ marginBottom: 6 }}>{t('dash.mcpLabel')}</div>
              <CopyRow value={`POST ${origin}/mcp`} />
            </div>
          </div>
        </section>

        <section className="card">
          <div className="card-head">
            <h2 className="card-title">{t('dash.keyTitle')}</h2>
            <span className="card-note">{t('dash.keyNote')}</span>
          </div>
          {tenant ? (
            <div className="stack" style={{ gap: 12 }}>
              <CopyRow value={tenant.api_key} />
              <p className="dim" style={{ fontSize: 13 }}>
                {t('dash.keyHint')}
              </p>
            </div>
          ) : (
            <Skeleton h={40} />
          )}
        </section>
      </div>
    </>
  )
}
