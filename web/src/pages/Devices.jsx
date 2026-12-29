import React, { useEffect, useState } from 'react'
import {
  ChatCircleText, DeviceMobile, LinkSimple, PencilSimple, Plus, Trash, WarningCircle,
} from '@phosphor-icons/react'
import { api } from '../api.js'
import { useApp } from '../App.jsx'
import { useI18n } from '../i18n/index.jsx'
import Panel from '../components/Panel.jsx'
import { EmptyState, FieldError, LiveBadge, Skeleton, Tag } from '../components/ui.jsx'

export default function Devices() {
  const { toast } = useApp()
  const { t, dateLocale } = useI18n()
  const [devices, setDevices] = useState(null)
  const [agents, setAgents] = useState([])
  const [code, setCode] = useState('')
  const [bindError, setBindError] = useState('')
  const [editing, setEditing] = useState(null)
  const [convs, setConvs] = useState(null)
  const [pendingDelete, setPendingDelete] = useState(null)

  useEffect(() => {
    let alive = true
    const pull = () => {
      api('/devices').then(d => alive && setDevices(d)).catch(() => {})
      api('/agents').then(a => alive && setAgents(a)).catch(() => {})
    }
    pull()
    const timer = setInterval(pull, 8000)
    return () => { alive = false; clearInterval(timer) }
  }, [])

  async function bind(e) {
    e.preventDefault()
    setBindError('')
    if (!/^\d{6}$/.test(code)) {
      setBindError(t('dev.codeInvalid'))
      return
    }
    try {
      await api('/devices/bind', { method: 'POST', body: { code } })
      setCode('')
      toast(t('dev.bound'))
      const d = await api('/devices'); setDevices(d)
    } catch (err) {
      setBindError(err.message)
    }
  }

  async function saveEdit(e) {
    e.preventDefault()
    await api(`/devices/${editing.id}`, {
      method: 'PUT',
      body: { name: editing.name, agent_id: editing.agent_id || null },
    })
    setEditing(null)
    toast(t('dev.updated'))
    setDevices(await api('/devices'))
  }

  async function doDelete() {
    await api(`/devices/${pendingDelete.id}`, { method: 'DELETE' })
    setPendingDelete(null)
    toast(t('dev.deleted'))
    setDevices(await api('/devices'))
  }

  async function openConversations(id) {
    const items = await api(`/devices/${id}/conversations`)
    setConvs({ id, items: items.reverse() })
  }

  return (
    <>
      <div className="page-head">
        <div>
          <h1 className="page-title">{t('dev.title')}</h1>
          <p className="page-sub">{t('dev.sub')}</p>
        </div>
        <span className="card-note">
          {devices ? t('dev.count', { n: devices.length }) : t('common.loading')}
        </span>
      </div>

      <section className="card" style={{ marginBottom: 24 }}>
        <div className="card-head">
          <h2 className="card-title">{t('dev.bindTitle')}</h2>
          <span className="card-note">{t('dev.bindNote')}</span>
        </div>
        <form onSubmit={bind} className="row wrap" style={{ gap: 12, alignItems: 'flex-start' }}>
          <div style={{ flex: '0 1 220px' }}>
            <input
              className={`input mono${bindError ? ' input-invalid' : ''}`}
              value={code} inputMode="numeric" maxLength={6}
              placeholder={t('dev.codePlaceholder')}
              aria-label={t('dev.codeLabel')}
              onChange={e => { setCode(e.target.value.replace(/\D/g, '')); setBindError('') }}
            />
            <FieldError>{bindError}</FieldError>
          </div>
          <button className="btn btn-primary" disabled={code.length !== 6}>
            <LinkSimple size={16} />{t('dev.bind')}
          </button>
        </form>
      </section>

      <section className="card">
        <div className="card-head">
          <h2 className="card-title">{t('dev.listTitle')}</h2>
        </div>

        {!devices ? (
          <div className="stack" style={{ gap: 14 }}>
            {Array.from({ length: 4 }).map((_, i) => <Skeleton key={i} h={16} w={i % 2 ? '62%' : '48%'} />)}
          </div>
        ) : devices.length === 0 ? (
          <EmptyState
            icon={<DeviceMobile size={24} />}
            title={t('dev.emptyTitle')}
            text={t('dev.emptyText')}
          />
        ) : (
          <div className="table-wrap">
            <table className="table">
              <thead>
                <tr>
                  <th>{t('dev.colStatus')}</th><th>{t('dev.colName')}</th><th>{t('dev.colMac')}</th>
                  <th>{t('dev.colBoard')}</th><th>{t('dev.colFirmware')}</th>
                  <th>{t('dev.colAgent')}</th><th>{t('dev.colLastSeen')}</th>
                  <th style={{ textAlign: 'right' }}>{t('dev.colActions')}</th>
                </tr>
              </thead>
              <tbody>
                {devices.map(d => (
                  <tr key={d.id}>
                    <td><LiveBadge online={d.online} /></td>
                    <td style={{ fontWeight: 500 }}>{d.name}</td>
                    <td className="mono dim">{d.mac}</td>
                    <td className="dim">{d.board || '—'}</td>
                    <td className="mono dim">{d.firmware || '—'}</td>
                    <td>{d.agent?.name || <span className="dim">{t('common.unbound')}</span>}</td>
                    <td className="dim">
                      {d.last_seen_at ? new Date(d.last_seen_at).toLocaleString(dateLocale) : '—'}
                    </td>
                    <td>
                      <div className="actions">
                        <button className="btn btn-ghost btn-sm" onClick={() => setEditing({ ...d })}>
                          <PencilSimple size={14} />{t('common.edit')}
                        </button>
                        <button className="btn btn-ghost btn-sm" onClick={() => openConversations(d.id)}>
                          <ChatCircleText size={14} />{t('dev.chat')}
                        </button>
                        <button className="btn btn-ghost btn-sm" onClick={() => setPendingDelete(d)}
                          aria-label={t('common.deleteAria', { name: d.name })}>
                          <Trash size={14} />
                        </button>
                      </div>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </section>

      {editing && (
        <Panel
          title={t('dev.editTitle')}
          description={editing.mac}
          onClose={() => setEditing(null)}
          footer={
            <>
              <button className="btn btn-ghost" onClick={() => setEditing(null)}>{t('common.cancel')}</button>
              <button className="btn btn-primary" onClick={saveEdit}>{t('common.save')}</button>
            </>
          }
        >
          <form onSubmit={saveEdit}>
            <div className="field">
              <label htmlFor="dev-name">{t('dev.editName')}</label>
              <input id="dev-name" className="input" value={editing.name}
                onChange={e => setEditing({ ...editing, name: e.target.value })} />
            </div>
            <div className="field">
              <label htmlFor="dev-agent">{t('dev.editAgent')}</label>
              <select id="dev-agent" className="select" value={editing.agent_id || ''}
                onChange={e => setEditing({ ...editing, agent_id: e.target.value ? Number(e.target.value) : null })}>
                <option value="">{t('common.unbound')}</option>
                {agents.map(a => <option key={a.id} value={a.id}>{a.name}</option>)}
              </select>
              <div className="help">{t('dev.editAgentHelp')}</div>
            </div>
          </form>
        </Panel>
      )}

      {pendingDelete && (
        <Panel
          title={t('dev.deleteTitle')}
          onClose={() => setPendingDelete(null)}
          footer={
            <>
              <button className="btn btn-ghost" onClick={() => setPendingDelete(null)}>{t('common.cancel')}</button>
              <button className="btn btn-danger" onClick={doDelete}>{t('dev.deleteConfirm')}</button>
            </>
          }
        >
          <div className="notice notice-warn">
            <WarningCircle size={16} weight="fill" />
            {t('dev.deleteWarn')}
          </div>
          <p className="dim" style={{ marginTop: 12 }}>
            {pendingDelete.name} · <span className="mono">{pendingDelete.mac}</span>
          </p>
        </Panel>
      )}

      {convs && (
        <Panel title={t('dev.convTitle')} description={t('dev.convCount', { n: convs.items.length })} onClose={() => setConvs(null)}>
          {convs.items.length === 0 ? (
            <p className="dim">{t('dev.convEmpty')}</p>
          ) : (
            <div className="stack" style={{ gap: 16 }}>
              {convs.items.map(m => (
                <div key={m.id}>
                  <Tag tone={m.role === 'user' ? 'idle' : 'live'}>
                    {m.role === 'user' ? t('dev.roleUser') : t('dev.roleAssistant')}
                  </Tag>
                  <div style={{ marginTop: 6, lineHeight: '22px' }}>{m.content}</div>
                </div>
              ))}
            </div>
          )}
        </Panel>
      )}
    </>
  )
}
