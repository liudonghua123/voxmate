import React, { useEffect, useState } from 'react'
import { DownloadSimple, Plus, Trash } from '@phosphor-icons/react'
import { api } from '../api.js'
import { useApp } from '../App.jsx'
import { useI18n } from '../i18n/index.jsx'
import Panel from '../components/Panel.jsx'
import { EmptyState, FieldError, Skeleton, Tag } from '../components/ui.jsx'

const EMPTY = { board: '', version: '', url: '', force: false }

export default function Firmware() {
  const { toast } = useApp()
  const { t, dateLocale } = useI18n()
  const [items, setItems] = useState(null)
  const [editing, setEditing] = useState(null)
  const [error, setError] = useState('')

  useEffect(() => {
    api('/firmware').then(setItems).catch(() => {})
  }, [])

  async function save() {
    setError('')
    if (!editing.board.trim() || !editing.version.trim() || !editing.url.trim()) {
      setError(t('fw.required'))
      return
    }
    try {
      await api('/firmware', { method: 'POST', body: editing })
      setEditing(null)
      toast(t('fw.published'))
      setItems(await api('/firmware'))
    } catch (err) {
      setError(err.message)
    }
  }

  async function remove(id) {
    await api(`/firmware/${id}`, { method: 'DELETE' })
    toast(t('fw.deleted'))
    setItems(await api('/firmware'))
  }

  return (
    <>
      <div className="page-head">
        <div>
          <h1 className="page-title">{t('fw.title')}</h1>
          <p className="page-sub">{t('fw.sub')}</p>
        </div>
        <button className="btn btn-primary" onClick={() => { setEditing({ ...EMPTY }); setError('') }}>
          <Plus size={16} />{t('fw.publish')}
        </button>
      </div>

      <section className="card">
        {!items ? (
          <div className="stack" style={{ gap: 14 }}>
            {Array.from({ length: 3 }).map((_, i) => <Skeleton key={i} h={16} w={i % 2 ? '58%' : '40%'} />)}
          </div>
        ) : items.length === 0 ? (
          <EmptyState
            icon={<DownloadSimple size={24} />}
            title={t('fw.emptyTitle')}
            text={t('fw.emptyText')}
            action={
              <button className="btn btn-primary" onClick={() => setEditing({ ...EMPTY })}>
                <Plus size={16} />{t('fw.publish')}
              </button>
            }
          />
        ) : (
          <div className="table-wrap">
            <table className="table">
              <thead>
                <tr>
                  <th>{t('fw.colBoard')}</th><th>{t('fw.colVersion')}</th><th>{t('fw.colUrl')}</th>
                  <th>{t('fw.colPolicy')}</th><th>{t('fw.colCreated')}</th>
                  <th style={{ textAlign: 'right' }}>{t('fw.colActions')}</th>
                </tr>
              </thead>
              <tbody>
                {items.map(f => (
                  <tr key={f.id}>
                    <td style={{ fontWeight: 500 }}>{f.board}</td>
                    <td className="mono">{f.version}</td>
                    <td className="mono dim" style={{ maxWidth: 300, overflow: 'hidden', textOverflow: 'ellipsis' }}>{f.url}</td>
                    <td>{f.force ? <Tag tone="warn">{t('fw.force')}</Tag> : <Tag tone="idle">{t('fw.newerOnly')}</Tag>}</td>
                    <td className="dim">{new Date(f.created_at).toLocaleString(dateLocale)}</td>
                    <td>
                      <div className="actions">
                        <button className="btn btn-ghost btn-sm" onClick={() => remove(f.id)}
                          aria-label={t('common.deleteAria', { name: `${f.board} ${f.version}` })}>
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
          title={t('fw.publishTitle')}
          description={t('fw.publishDesc')}
          onClose={() => setEditing(null)}
          footer={
            <>
              <button className="btn btn-ghost" onClick={() => setEditing(null)}>{t('common.cancel')}</button>
              <button className="btn btn-primary" onClick={save}>{t('common.publish')}</button>
            </>
          }
        >
          <div className="field">
            <label htmlFor="fw-board">{t('fw.board')}</label>
            <input id="fw-board" className={`input${error ? ' input-invalid' : ''}`} value={editing.board}
              placeholder="breadboard" onChange={e => setEditing({ ...editing, board: e.target.value })} />
          </div>
          <div className="field">
            <label htmlFor="fw-version">{t('fw.version')}</label>
            <input id="fw-version" className="input mono" value={editing.version} placeholder="1.2.0"
              onChange={e => setEditing({ ...editing, version: e.target.value })} />
          </div>
          <div className="field">
            <label htmlFor="fw-url">{t('fw.url')}</label>
            <input id="fw-url" className="input mono" value={editing.url}
              placeholder="https://cdn.example.com/breadboard/1.2.0.bin"
              onChange={e => setEditing({ ...editing, url: e.target.value })} />
          </div>
          <label className="checkbox">
            <input type="checkbox" checked={editing.force}
              onChange={e => setEditing({ ...editing, force: e.target.checked })} />
            {t('fw.forceLabel')}
          </label>
          <FieldError>{error}</FieldError>
        </Panel>
      )}
    </>
  )
}
