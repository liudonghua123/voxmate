import React, { useEffect, useState } from 'react'
import { Plus, Robot, Trash } from '@phosphor-icons/react'
import { api } from '../api.js'
import { useApp } from '../App.jsx'
import { useI18n } from '../i18n/index.jsx'
import Panel from '../components/Panel.jsx'
import { EmptyState, FieldError, Skeleton, Tag } from '../components/ui.jsx'

const EMPTY = {
  name: '', description: '', system_prompt: '', llm_model: '', voice: 'alloy',
  language: 'zh-CN', memory: true,
}

export default function Agents() {
  const { toast } = useApp()
  const { t } = useI18n()
  const [agents, setAgents] = useState(null)
  const [editing, setEditing] = useState(null)
  const [error, setError] = useState('')

  useEffect(() => {
    api('/agents').then(setAgents).catch(() => {})
  }, [])

  async function save() {
    setError('')
    if (!editing.name.trim()) {
      setError(t('ag.nameRequired'))
      return
    }
    try {
      if (editing.id) {
        await api(`/agents/${editing.id}`, { method: 'PUT', body: editing })
      } else {
        await api('/agents', { method: 'POST', body: editing })
      }
      setEditing(null)
      toast(t('ag.saved'))
      setAgents(await api('/agents'))
    } catch (err) {
      setError(err.message)
    }
  }

  async function remove(id) {
    await api(`/agents/${id}`, { method: 'DELETE' })
    toast(t('ag.deleted'))
    setAgents(await api('/agents'))
  }

  return (
    <>
      <div className="page-head">
        <div>
          <h1 className="page-title">{t('ag.title')}</h1>
          <p className="page-sub">{t('ag.sub')}</p>
        </div>
        <button className="btn btn-primary" onClick={() => { setEditing({ ...EMPTY }); setError('') }}>
          <Plus size={16} />{t('ag.new')}
        </button>
      </div>

      <section className="card">
        {!agents ? (
          <div className="stack" style={{ gap: 14 }}>
            {Array.from({ length: 3 }).map((_, i) => <Skeleton key={i} h={16} w={i % 2 ? '58%' : '40%'} />)}
          </div>
        ) : agents.length === 0 ? (
          <EmptyState
            icon={<Robot size={24} />}
            title={t('ag.emptyTitle')}
            text={t('ag.emptyText')}
            action={
              <button className="btn btn-primary" onClick={() => setEditing({ ...EMPTY })}>
                <Plus size={16} />{t('ag.new')}
              </button>
            }
          />
        ) : (
          <div className="table-wrap">
            <table className="table">
              <thead>
                <tr>
                  <th>{t('ag.colName')}</th><th>{t('ag.colDescription')}</th><th>{t('ag.colModel')}</th>
                  <th>{t('ag.colVoice')}</th><th>{t('ag.colLanguage')}</th>
                  <th style={{ textAlign: 'right' }}>{t('ag.colActions')}</th>
                </tr>
              </thead>
              <tbody>
                {agents.map(a => (
                  <tr key={a.id}>
                    <td style={{ fontWeight: 500 }}>{a.name}</td>
                    <td className="dim">{a.description || '—'}</td>
                    <td className="mono dim">{a.llm_model || t('ag.serverDefault')}</td>
                    <td className="dim">{a.voice}</td>
                    <td><Tag tone="idle">{a.language}</Tag></td>
                    <td>
                      <div className="actions">
                        <button className="btn btn-ghost btn-sm" onClick={() => { setEditing({ ...a }); setError('') }}>
                          {t('common.edit')}
                        </button>
                        <button className="btn btn-ghost btn-sm" onClick={() => remove(a.id)}
                          aria-label={t('common.deleteAria', { name: a.name })}>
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
          title={editing.id ? t('ag.editTitle') : t('ag.newTitle')}
          onClose={() => setEditing(null)}
          footer={
            <>
              <button className="btn btn-ghost" onClick={() => setEditing(null)}>{t('common.cancel')}</button>
              <button className="btn btn-primary" onClick={save}>{t('common.save')}</button>
            </>
          }
        >
          <div className="field">
            <label htmlFor="ag-name">{t('ag.name')}</label>
            <input id="ag-name" className={`input${error ? ' input-invalid' : ''}`} value={editing.name}
              onChange={e => setEditing({ ...editing, name: e.target.value })} />
            <FieldError>{error}</FieldError>
          </div>
          <div className="field">
            <label htmlFor="ag-desc">{t('ag.description')}</label>
            <input id="ag-desc" className="input" value={editing.description || ''}
              onChange={e => setEditing({ ...editing, description: e.target.value })} />
          </div>
          <div className="field">
            <label htmlFor="ag-prompt">{t('ag.prompt')}</label>
            <textarea id="ag-prompt" className="textarea" value={editing.system_prompt || ''}
              onChange={e => setEditing({ ...editing, system_prompt: e.target.value })} />
            <div className="help">{t('ag.promptHelp')}</div>
          </div>
          <div className="form-grid">
            <div className="field">
              <label htmlFor="ag-model">{t('ag.model')}</label>
              <input id="ag-model" className="input mono" placeholder={t('ag.modelPlaceholder')} value={editing.llm_model || ''}
                onChange={e => setEditing({ ...editing, llm_model: e.target.value })} />
            </div>
            <div className="field">
              <label htmlFor="ag-voice">{t('ag.voice')}</label>
              <select id="ag-voice" className="select" value={editing.voice}
                onChange={e => setEditing({ ...editing, voice: e.target.value })}>
                <option value="alloy">alloy</option>
                <option value="nova">nova</option>
                <option value="shimmer">shimmer</option>
                <option value="xiaozhi">{t('ag.voiceXiaozhi')}</option>
              </select>
            </div>
          </div>
          <div className="field">
            <label htmlFor="ag-lang">{t('ag.language')}</label>
            <select id="ag-lang" className="select" value={editing.language}
              onChange={e => setEditing({ ...editing, language: e.target.value })}>
              <option value="zh-CN">中文</option>
              <option value="en-US">English</option>
              <option value="ja-JP">日本語</option>
            </select>
          </div>
          <label className="checkbox">
            <input type="checkbox" checked={!!editing.memory}
              onChange={e => setEditing({ ...editing, memory: e.target.checked })} />
            {t('ag.memory')}
          </label>
        </Panel>
      )}
    </>
  )
}
