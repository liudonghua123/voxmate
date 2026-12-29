import React, { useEffect } from 'react'
import { X } from '@phosphor-icons/react'
import { useI18n } from '../i18n/index.jsx'

/** Slide-over panel: replaces modal dialogs for editing flows. */
export default function Panel({ title, description, onClose, children, footer }) {
  const { t } = useI18n()

  useEffect(() => {
    function onKey(e) { if (e.key === 'Escape') onClose() }
    document.addEventListener('keydown', onKey)
    return () => document.removeEventListener('keydown', onKey)
  }, [onClose])

  return (
    <>
      <div className="scrim" onClick={onClose} aria-hidden="true" />
      <aside className="panel" role="dialog" aria-modal="true" aria-label={title}>
        <div className="panel-head">
          <div>
            <div className="panel-title">{title}</div>
            {description && <div className="card-note" style={{ marginTop: 4 }}>{description}</div>}
          </div>
          <button className="btn btn-ghost btn-sm" onClick={onClose} aria-label={t('shell.close')}>
            <X size={16} />
          </button>
        </div>
        <div className="panel-body">{children}</div>
        {footer && <div className="panel-foot">{footer}</div>}
      </aside>
    </>
  )
}
