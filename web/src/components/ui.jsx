import React from 'react'
import { Check, Copy, WarningCircle, X } from '@phosphor-icons/react'
import { useI18n } from '../i18n/index.jsx'

/* ---------- status badge ---------- */
export function LiveBadge({ online }) {
  const { t } = useI18n()
  return (
    <span className={`badge ${online ? 'badge-live' : 'badge-idle'}`}>
      <span className={`dot ${online ? 'dot-live' : ''}`} />
      {online ? t('common.online') : t('common.offline')}
    </span>
  )
}

export function Tag({ tone = 'idle', children }) {
  return <span className={`badge badge-${tone}`}>{children}</span>
}

/* ---------- stat card ---------- */
export function Stat({ label, value, unit, icon }) {
  return (
    <div className="stat">
      <div className="stat-label">{icon}{label}</div>
      <div className="stat-value">
        {value}
        {unit && <span className="unit">{unit}</span>}
      </div>
    </div>
  )
}

/* ---------- skeleton ---------- */
export function Skeleton({ h = 16, w = '100%', r = 6, style }) {
  return <div className="skeleton" style={{ height: h, width: w, borderRadius: r, ...style }} />
}

export function TableSkeleton({ rows = 5, cols = 4 }) {
  return (
    <div className="stack" style={{ gap: 12 }}>
      {Array.from({ length: rows }).map((_, i) => (
        <div key={i} className="row" style={{ gap: 16 }}>
          {Array.from({ length: cols }).map((__, j) => (
            <Skeleton key={j} h={14} w={j === 0 ? '28%' : '16%'} />
          ))}
        </div>
      ))}
    </div>
  )
}

/* ---------- empty state ---------- */
export function EmptyState({ icon, title, text, action }) {
  return (
    <div className="empty-state">
      <div className="empty-icon">{icon}</div>
      <div className="empty-title">{title}</div>
      <p className="empty-text">{text}</p>
      {action}
    </div>
  )
}

/* ---------- inline error ---------- */
export function FieldError({ children }) {
  if (!children) return null
  return (
    <div className="field-error">
      <WarningCircle size={14} weight="fill" />
      {children}
    </div>
  )
}

/* ---------- copyable code row ---------- */
export function CopyRow({ value }) {
  const [done, setDone] = React.useState(false)
  const { t } = useI18n()
  async function copy() {
    try {
      await navigator.clipboard.writeText(value)
      setDone(true)
      setTimeout(() => setDone(false), 1600)
    } catch { /* clipboard unavailable */ }
  }
  return (
    <div className="copy-row">
      <div className="code">{value}</div>
      <button className="btn btn-sm" onClick={copy} aria-label={t('common.copy')}>
        {done ? <Check size={14} weight="bold" /> : <Copy size={14} />}
        {done ? t('common.copied') : t('common.copy')}
      </button>
    </div>
  )
}

/* ---------- inline notice ---------- */
export function Notice({ tone = 'plain', children }) {
  return <div className={`notice${tone === 'bad' ? ' notice-bad' : tone === 'warn' ? ' notice-warn' : ''}`}>{children}</div>
}

/* ---------- segmented control ---------- */
export function Segmented({ value, onChange, options }) {
  return (
    <div className="segmented" role="tablist">
      {options.map(o => (
        <button
          key={o.value} type="button" role="tab"
          aria-selected={value === o.value}
          onClick={() => onChange(o.value)}
        >
          {o.label}
        </button>
      ))}
    </div>
  )
}
