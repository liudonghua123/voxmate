import React, { useCallback, useEffect, useRef, useState } from 'react'
import {
  ArrowsClockwise, Broadcast, Cpu, Microphone, PaperPlaneTilt, Plus,
  Stop, Trash, WarningCircle, X,
} from '@phosphor-icons/react'
import { api, getToken } from '../api.js'
import { useApp } from '../App.jsx'
import { useI18n } from '../i18n/index.jsx'
import Panel from '../components/Panel.jsx'
import { EmptyState, FieldError, Skeleton, Tag } from '../components/ui.jsx'

const EMPTY = { label: '', board: 'voxmate-sim', firmware: '1.0.0-sim' }

const PHASE_TONE = {
  online: 'live', activation: 'warn', boot: 'idle', connecting: 'warn',
  offline: 'bad', stopped: 'idle',
}

export default function Simulator() {
  const { toast } = useApp()
  const { t } = useI18n()
  const [items, setItems] = useState(null)
  const [selected, setSelected] = useState(null)
  const [events, setEvents] = useState([])
  const [creating, setCreating] = useState(null)
  const [form, setForm] = useState(EMPTY)
  const [error, setError] = useState('')
  const [sayText, setSayText] = useState('')
  const logRef = useRef(null)

  const refresh = useCallback(async () => {
    try {
      const data = await api('/simulator')
      setItems(data.devices)
      setSelected(prev => {
        if (!prev) return data.devices[0]?.id ?? null
        return data.devices.some(d => d.id === prev) ? prev : (data.devices[0]?.id ?? null)
      })
    } catch { /* transient */ }
  }, [])

  useEffect(() => {
    refresh()
    const timer = setInterval(refresh, 3000)
    return () => clearInterval(timer)
  }, [refresh])

  // Stream live firmware telemetry via fetch (keeps Bearer auth header).
  useEffect(() => {
    if (!selected) { setEvents([]); return }
    const ctrl = new AbortController()
    setEvents([])
    ;(async () => {
      try {
        const resp = await fetch(`/api/v1/simulator/${selected}/events`, {
          headers: { Authorization: `Bearer ${getToken()}` },
          signal: ctrl.signal,
        })
        if (!resp.ok || !resp.body) return
        const reader = resp.body.getReader()
        const dec = new TextDecoder()
        let buf = ''
        while (true) {
          const { done, value } = await reader.read()
          if (done) break
          buf += dec.decode(value, { stream: true })
          const parts = buf.split('\n\n')
          buf = parts.pop() || ''
          for (const part of parts) {
            const line = part.split('\n').find(l => l.startsWith('data: '))
            if (!line) continue
            try {
              const ev = JSON.parse(line.slice(6))
              setEvents(prev => [...prev.slice(-150), ev])
            } catch { /* ignore */ }
          }
        }
      } catch { /* aborted or offline */ }
    })()
    return () => ctrl.abort()
  }, [selected])

  useEffect(() => {
    if (logRef.current) logRef.current.scrollTop = logRef.current.scrollHeight
  }, [events])

  async function create() {
    setError('')
    try {
      const created = await api('/simulator', { method: 'POST', body: form })
      setCreating(null)
      setForm(EMPTY)
      toast(t('sim.created'))
      setSelected(created.id)
      await refresh()
    } catch (err) {
      setError(err.message)
    }
  }

  async function command(cmd, text) {
    if (!selected) return
    try {
      await api(`/simulator/${selected}/command`, { method: 'POST', body: { command: cmd, text } })
      if (cmd === 'say') {
        setSayText('')
        toast(t('sim.commandSent'))
      }
      await refresh()
    } catch (err) {
      toast(err.message)
    }
  }

  async function remove() {
    if (!selected) return
    await api(`/simulator/${selected}`, { method: 'DELETE' })
    toast(t('sim.removed'))
    setSelected(null)
    await refresh()
  }

  const active = items?.find(d => d.id === selected) || null

  return (
    <>
      <div className="page-head">
        <div>
          <h1 className="page-title">{t('sim.title')}</h1>
          <p className="page-sub">{t('sim.subtitle')}</p>
        </div>
        <button className="btn btn-primary" onClick={() => { setCreating(true); setForm(EMPTY); setError('') }}>
          <Plus size={16} />{t('sim.create')}
        </button>
      </div>

      <div className="two-col">
        <section className="stack" style={{ gap: 12 }}>
          {!items ? (
            <div className="card stack" style={{ gap: 12 }}>
              {Array.from({ length: 3 }).map((_, i) => <Skeleton key={i} h={64} />)}
            </div>
          ) : items.length === 0 ? (
            <div className="card">
              <EmptyState
                icon={<Cpu size={24} />}
                title={t('sim.emptyTitle')}
                text={t('sim.emptyText')}
                action={
                  <button className="btn btn-primary" onClick={() => setCreating(true)}>
                    <Plus size={16} />{t('sim.create')}
                  </button>
                }
              />
            </div>
          ) : items.map(d => (
            <button
              key={d.id} type="button"
              className={`sim-card${d.id === selected ? ' selected' : ''}`}
              onClick={() => setSelected(d.id)}
              aria-pressed={d.id === selected}
            >
              <div className="row" style={{ justifyContent: 'space-between', width: '100%' }}>
                <div className="row" style={{ gap: 10 }}>
                  <span className="sim-led" style={{ background: d.led.on ? d.led.color : 'var(--surface-3)' }} />
                  <strong>{d.label}</strong>
                </div>
                <Tag tone={PHASE_TONE[d.phase] || 'idle'}>{t(`sim.phase.${d.phase}`) || d.phase}</Tag>
              </div>
              <div className="code" style={{ marginTop: 8 }}>{d.mac}</div>
              {d.activation_code && (
                <div className="sim-code">{t('sim.code')}: <span>{d.activation_code}</span></div>
              )}
              <div className="sim-metrics">
                <span>{t('sim.volume')} <b>{d.volume}</b></span>
                <span>{t('sim.framesIn')} <b>{d.framesIn}</b></span>
                <span>{t('sim.framesOut')} <b>{d.framesOut}</b></span>
                <span>{t('sim.toolsCalled')} <b>{d.toolsCalled}</b></span>
                <span>{t('sim.pushes')} <b>{d.pushes}</b></span>
              </div>
              {d.display && <div className="sim-display">{d.display}</div>}
            </button>
          ))}
        </section>

        <section className="card sim-telemetry">
          <div className="row" style={{ justifyContent: 'space-between' }}>
            <div>
              <div className="card-title">{t('sim.telemetry')}</div>
              {active && <div className="card-note" style={{ marginTop: 2 }}>{active.label} · {active.mac}</div>}
            </div>
            {active && (
              <button className="btn btn-ghost btn-sm" onClick={() => setEvents([])} aria-label={t('sim.clear')}>
                <X size={14} />{t('sim.clear')}
              </button>
            )}
          </div>

          {!active ? (
            <div className="empty-state" style={{ padding: '32px 0' }}>
              <div className="empty-text">{t('sim.telemetryEmpty')}</div>
            </div>
          ) : (
            <>
              <div className="sim-log" ref={logRef}>
                {events.length === 0 ? (
                  <div className="card-note">—</div>
                ) : events.map((ev, i) => (
                  <div className="sim-log-row" key={i}>
                    <span className="sim-log-time">{new Date(ev.ts).toLocaleTimeString()}</span>
                    <span className="sim-log-kind">{ev.kind}</span>
                    <span className="sim-log-msg">{ev.message}</span>
                  </div>
                ))}
              </div>

              <div className="sim-controls">
                <div className="row" style={{ gap: 8, width: '100%' }}>
                  <input
                    className="input" value={sayText} onChange={e => setSayText(e.target.value)}
                    placeholder={t('sim.sayPlaceholder')}
                    onKeyDown={e => { if (e.key === 'Enter' && sayText.trim()) command('say', sayText.trim()) }}
                    aria-label={t('sim.say')}
                  />
                  <button className="btn btn-primary btn-sm" disabled={!sayText.trim()}
                    onClick={() => command('say', sayText.trim())}>
                    <PaperPlaneTilt size={15} />{t('sim.say')}
                  </button>
                </div>
                <div className="row" style={{ gap: 6, flexWrap: 'wrap' }}>
                  <button className="btn btn-sm" onClick={() => command('wake')}>
                    <Microphone size={14} />{t('sim.wake')}
                  </button>
                  <button className="btn btn-sm" onClick={() => command('abort')}>
                    <Stop size={14} />{t('sim.abort')}
                  </button>
                  <button className="btn btn-sm" onClick={() => command('reboot')}>
                    <ArrowsClockwise size={14} />{t('sim.reboot')}
                  </button>
                  <button className="btn btn-ghost btn-sm" onClick={remove}>
                    <Trash size={14} />{t('sim.remove')}
                  </button>
                </div>
              </div>
            </>
          )}
        </section>
      </div>

      {creating && (
        <Panel title={t('sim.createTitle')} description={t('sim.createDesc')} onClose={() => setCreating(null)}>
          <div className="stack" style={{ gap: 14 }}>
            <label className="field">
              <span className="field-label">{t('sim.label')}</span>
              <input className="input" value={form.label} onChange={e => setForm({ ...form, label: e.target.value })}
                placeholder={t('sim.labelPlaceholder')} />
            </label>
            <label className="field">
              <span className="field-label">{t('sim.board')}</span>
              <input className="input" value={form.board} onChange={e => setForm({ ...form, board: e.target.value })} />
            </label>
            <label className="field">
              <span className="field-label">{t('sim.version')}</span>
              <input className="input" value={form.firmware} onChange={e => setForm({ ...form, firmware: e.target.value })} />
            </label>
            <FieldError>{error}</FieldError>
            <div className="row" style={{ gap: 8 }}>
              <button className="btn btn-primary" onClick={create}>
                <Broadcast size={15} />{t('sim.create')}
              </button>
              <button className="btn" onClick={() => setCreating(null)}>
                <WarningCircle size={15} />{t('common.cancel')}
              </button>
            </div>
          </div>
        </Panel>
      )}
    </>
  )
}
