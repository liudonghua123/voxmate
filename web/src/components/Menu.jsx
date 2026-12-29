import React, { useEffect, useRef, useState } from 'react'
import { Check } from '@phosphor-icons/react'

/**
 * Lightweight popover menu: anchored trigger + floating list.
 * Closes on outside click, Escape, or item selection.
 */
export default function Menu({ trigger, items, label, title, align = 'right' }) {
  const [open, setOpen] = useState(false)
  const rootRef = useRef(null)

  useEffect(() => {
    if (!open) return
    function onDown(e) {
      if (rootRef.current && !rootRef.current.contains(e.target)) setOpen(false)
    }
    function onKey(e) {
      if (e.key === 'Escape') setOpen(false)
    }
    document.addEventListener('mousedown', onDown)
    document.addEventListener('keydown', onKey)
    return () => {
      document.removeEventListener('mousedown', onDown)
      document.removeEventListener('keydown', onKey)
    }
  }, [open])

  return (
    <div className="menu-wrap" ref={rootRef}>
      <button
        type="button"
        className="btn btn-ghost btn-sm icon-btn"
        aria-label={label}
        title={title || label}
        aria-haspopup="menu"
        aria-expanded={open}
        onClick={() => setOpen(v => !v)}
      >
        {trigger}
      </button>
      {open && (
        <div className="menu-pop" role="menu" data-align={align}>
          {items.map(it => (
            <button
              key={it.value}
              type="button"
              role="menuitemradio"
              aria-checked={it.checked}
              className={`menu-item${it.checked ? ' checked' : ''}`}
              onClick={() => { it.onSelect(); setOpen(false) }}
            >
              <span className="menu-item-icon">{it.icon}</span>
              <span className="menu-item-label">{it.label}</span>
              {it.checked && <Check size={14} weight="bold" className="menu-item-check" />}
            </button>
          ))}
        </div>
      )}
    </div>
  )
}
