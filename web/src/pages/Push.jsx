import React, { useEffect, useMemo, useRef, useState } from 'react'
import { Broadcast, Check, PaperPlaneTilt } from '@phosphor-icons/react'
import { api } from '../api.js'
import { useApp } from '../App.jsx'
import { useI18n } from '../i18n/index.jsx'
import { EmptyState, FieldError, Segmented, Skeleton, Tag } from '../components/ui.jsx'

export default function Push() {
  const { toast } = useApp()
  const { t } = useI18n()
  const [devices, setDevices] = useState(null)
  const [history, setHistory] = useState(null)
  const [target, setTarget] = useState(0)
  const [type, setType] = useState('notify')
  const [payload, setPayload] = useState('')
  const [error, setError] = useState('')
  const [sending, setSending] = useState(false)
  const autoPayload = useRef(null)

  const types = useMemo(() => [
    { value: 'notify', label: t('ps.typeNotify'), payload: t('ps.payloadNotify') },
    { value: 'alert', label: t('ps.typeAlert'), payload: t('ps.payloadAlert') },
    { value: 'system', label: t('ps.typeSystem'), payload: t('ps.payloadSystem') },
    { value: 'custom', label: t('ps.typeCustom'), payload: t('ps.payloadCustom') },
  ], [t])

  /* keep the sample payload in sync with the locale, but never clobber edits */
  useEffect(() => {
    setPayload(prev => {
      if (prev && prev !== autoPayload.current) return prev
      const next = types.find(x => x.value === type)?.payload ?? types[0].payload
      autoPayload.current = next
      return next
    })
  }, [types, type])

  useEffect(() => {
    let alive = true
    const pull = () => {
      api('/devices').then(d => alive && setDevices(d)).catch(() => {})
      api('/push').then(h => alive && setHistory(h)).catch(() => {})
    }
    pull()
    const timer = setInterval(pull, 8000)
    return () => { alive = false; clearInterval(timer) }
  }, [])

  function changeType(v) {
    setType(v)
    const next = types.find(x => x.value === v)?.payload ?? ''
    autoPayload.current = next
    setPayload(next)
    setError('')
  }

  async function send(e) {
    e.preventDefault()
    setError('')
    try { JSON.parse(payload) } catch { setError(t('ps.invalidJson')); return }
    setSending(true)
    try {
      const r = await api('/push', { method: 'POST', body: { device_id: target, type, payload } })
      toast(r.status === 'delivered' ? t('ps.delivered') : t('ps.queued'))
      setHistory(await api('/push'))
    } catch (err) {
      setError(err.message)
    } finally {
      setSending(false)
    }
  }

  const online = (devices || []).filter(d => d.online).length

  return (
    <>
      <div className="page-head">
        <div>
          <h1 className="page-title">{t('ps.title')}</h1>
          <p className="page-sub">{t('ps.sub')}</p>
        </div>
        <span className="card-note">{t('ps.onlineCount', { n: online })}</span>
      </div>

      <div className="two-col">
        <form className="card" onSubmit={send}>
          <div className="card-head">
            <h2 className="card-title">{t('ps.targetTitle')}</h2>
          </div>

          {!devices ? (
            <div className="stack" style={{ gap: 10 }}>
              {Array.from({ length: 3 }).map((_, i) => <Skeleton key={i} h={56} r={12} />)}
            </div>
          ) : (
            <div className="target-grid" role="radiogroup" aria-label={t('ps.targetTitle')}>
              <button type="button" role="radio" aria-checked={target === 0}
                className="target" onClick={() => setTarget(0)}>
                <span className="target-mark">
                  {target === 0 && <Check size={12} weight="bold" style={{ color: 'var(--mark-on-accent)' }} />}
                </span>
                <span>
                  <div className="target-name">{t('ps.allDevices')}</div>
                  <div className="target-meta">{t('ps.broadcastTo', { n: online })}</div>
                </span>
              </button>
              {devices.map(d => (
                <button key={d.id} type="button" role="radio" aria-checked={target === d.id}
                  className="target" onClick={() => setTarget(d.id)}>
                  <span className="target-mark">
                    {target === d.id && <Check size={12} weight="bold" style={{ color: 'var(--mark-on-accent)' }} />}
                  </span>
                  <span>
                    <div className="target-name">{d.name}</div>
                    <div className="target-meta">{d.mac} · {d.online ? t('common.online') : t('common.offline')}</div>
                  </span>
                </button>
              ))}
            </div>
          )}

          <div className="card-head" style={{ marginTop: 28 }}>
            <h2 className="card-title">{t('ps.typeTitle')}</h2>
          </div>
          <Segmented value={type} onChange={changeType} options={types.map(x => ({ value: x.value, label: x.label }))} />

          <div className="field" style={{ marginTop: 20 }}>
            <label htmlFor="payload">{t('ps.payloadLabel')}</label>
            <textarea id="payload" className={`textarea mono${error ? ' input-invalid' : ''}`}
              value={payload} onChange={e => { setPayload(e.target.value); setError('') }} />
            <FieldError>{error}</FieldError>
          </div>

          <button className="btn btn-primary" style={{ width: '100%' }} disabled={sending}>
            <PaperPlaneTilt size={16} weight="fill" />
            {sending ? t('ps.sending') : target === 0 ? t('ps.broadcastAction') : t('ps.sendTo', { id: target })}
          </button>
        </form>

        <section className="card">
          <div className="card-head">
            <h2 className="card-title">{t('ps.historyTitle')}</h2>
            <span className="card-note">{t('ps.historyNote')}</span>
          </div>
          {!history ? (
            <div className="stack" style={{ gap: 12 }}>
              {Array.from({ length: 4 }).map((_, i) => <Skeleton key={i} h={14} w={i % 2 ? '70%' : '50%'} />)}
            </div>
          ) : history.length === 0 ? (
            <EmptyState
              icon={<Broadcast size={24} />}
              title={t('ps.emptyTitle')}
              text={t('ps.emptyText')}
            />
          ) : (
            <div className="table-wrap">
              <table className="table table-compact">
                <thead>
                  <tr>
                    <th>{t('ps.colType')}</th><th>{t('ps.colTarget')}</th>
                    <th>{t('ps.colContent')}</th><th>{t('ps.colStatus')}</th>
                  </tr>
                </thead>
                <tbody>
                  {history.map(m => (
                    <tr key={m.id}>
                      <td><Tag tone="idle">{m.type}</Tag></td>
                      <td className="dim">{m.device_id ? `#${m.device_id}` : t('ps.broadcast')}</td>
                      <td className="mono dim" style={{ maxWidth: 200, overflow: 'hidden', textOverflow: 'ellipsis' }}>
                        {m.payload}
                      </td>
                      <td>{m.status === 'delivered'
                        ? <Tag tone="live">{t('ps.statusDelivered')}</Tag>
                        : <Tag tone="warn">{t('ps.statusPending')}</Tag>}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </section>
      </div>
    </>
  )
}
