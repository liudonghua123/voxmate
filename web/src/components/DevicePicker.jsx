import React, { useEffect, useMemo, useRef, useState } from 'react'
import { CaretDown, Check, MagnifyingGlass, X } from '@phosphor-icons/react'
import { useI18n } from '../i18n/index.jsx'

/* Searchable multi-select for push targets.
   value = [] means broadcast to all devices; otherwise an array of device IDs. */
export default function DevicePicker({ devices = [], value = [], onChange }) {
  const { t } = useI18n()
  const [open, setOpen] = useState(false)
  const [query, setQuery] = useState('')
  const root = useRef(null)
  const search = useRef(null)
  const trigger = useRef(null)

  useEffect(() => {
    function onPointerDown(e) {
      if (root.current && !root.current.contains(e.target)) setOpen(false)
    }
    function onKeyDown(e) {
      if (e.key === 'Escape' && open) {
        setOpen(false)
        trigger.current?.focus()
      }
    }
    document.addEventListener('pointerdown', onPointerDown)
    document.addEventListener('keydown', onKeyDown)
    return () => {
      document.removeEventListener('pointerdown', onPointerDown)
      document.removeEventListener('keydown', onKeyDown)
    }
  }, [open])

  useEffect(() => {
    if (open) {
      setQuery('')
      requestAnimationFrame(() => search.current?.focus())
    }
  }, [open])

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase()
    if (!q) return devices
    return devices.filter(d => `${d.name || ''} ${d.mac || ''}`.toLowerCase().includes(q))
  }, [devices, query])

  const selected = value.length ? devices.filter(d => value.includes(d.id)) : []

  function toggle(id) {
    if (value.includes(id)) onChange(value.filter(x => x !== id))
    else onChange([...value, id])
  }

  function remove(id) {
    onChange(value.filter(x => x !== id))
  }

  return (
    <div className="picker" data-open={open} ref={root}>
      <div
        ref={trigger}
        className="picker-trigger"
        role="combobox"
        tabIndex={0}
        aria-expanded={open}
        aria-haspopup="listbox"
        aria-label={t('ps.targetTitle')}
        onClick={() => setOpen(v => !v)}
        onKeyDown={e => {
          if (e.key === 'Enter' || e.key === ' ') {
            e.preventDefault()
            setOpen(true)
          }
        }}
      >
        {selected.length === 0 ? (
          <span className="picker-placeholder">{t('ps.allDevices')}</span>
        ) : selected.map(d => (
          <span className="picker-chip" key={d.id}>
            <span className="picker-chip-label">{d.name}</span>
            <button
              type="button"
              className="picker-chip-x"
              aria-label={t('ps.removeTarget', { name: d.name })}
              onClick={e => { e.stopPropagation(); remove(d.id) }}
            >
              <X size={12} weight="bold" />
            </button>
          </span>
        ))}
        <CaretDown size={16} className="picker-caret" />
      </div>

      {open && (
        <div className="picker-pop">
          <div className="picker-search">
            <MagnifyingGlass size={16} />
            <input
              ref={search}
              value={query}
              onChange={e => setQuery(e.target.value)}
              placeholder={t('ps.searchPlaceholder')}
              aria-label={t('ps.searchPlaceholder')}
            />
          </div>
          <div className="picker-list" role="listbox" aria-multiselectable="true">
            <button
              type="button"
              className="picker-option"
              role="option"
              aria-selected={value.length === 0}
              onClick={() => { onChange([]); setOpen(false) }}
            >
              <span className="picker-check">
                {value.length === 0 && <Check size={12} weight="bold" />}
              </span>
              <span className="picker-option-body">
                <span className="picker-option-name">{t('ps.allDevices')}</span>
              </span>
            </button>
            {filtered.length > 0 && <div className="picker-divider" />}
            {filtered.map(d => {
              const checked = value.includes(d.id)
              return (
                <button
                  key={d.id}
                  type="button"
                  className="picker-option"
                  role="option"
                  aria-selected={checked}
                  onClick={() => toggle(d.id)}
                >
                  <span className="picker-check">
                    {checked && <Check size={12} weight="bold" />}
                  </span>
                  <span className="picker-option-body">
                    <span className="picker-option-name">{d.name}</span>
                    <span className="picker-option-meta">
                      {d.mac} · {d.online ? t('common.online') : t('common.offline')}
                    </span>
                  </span>
                </button>
              )
            })}
            {filtered.length === 0 && <div className="picker-empty">{t('ps.noMatch')}</div>}
          </div>
        </div>
      )}
      <div className="picker-help">{t('ps.targetHelp')}</div>
    </div>
  )
}
