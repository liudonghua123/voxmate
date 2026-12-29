import React, { useEffect, useState } from 'react'
import { DeviceMobile, FloppyDisk, Plus, TerminalWindow, Trash, Wrench } from '@phosphor-icons/react'
import { api } from '../api.js'
import { useApp } from '../App.jsx'
import { useI18n } from '../i18n/index.jsx'
import Panel from '../components/Panel.jsx'
import { EmptyState, FieldError, Skeleton, Tag } from '../components/ui.jsx'

const EMPTY = {
  name: '', description: '', kind: 'http', endpoint: '', method: 'POST',
  headers: '{}', input_schema: '{\n  "type": "object",\n  "properties": {}\n}', enabled: true,
}

export default function Tools() {
  const { toast } = useApp()
  const { t } = useI18n()
  const [data, setData] = useState(null)
  const [editing, setEditing] = useState(null)
  const [error, setError] = useState('')
  const [testing, setTesting] = useState(null)
  const [testArgs, setTestArgs] = useState('{}')
  const [testResult, setTestResult] = useState(null)

  useEffect(() => {
    let alive = true
    const pull = () => api('/mcp/tools').then(d => alive && setData(d)).catch(() => {})
    pull()
    const timer = setInterval(pull, 8000)
    return () => { alive = false; clearInterval(timer) }
  }, [])

  async function save() {
    setError('')
    if (!editing.name.trim()) { setError(t('tl.nameRequired')); return }
    try { JSON.parse(editing.input_schema || '{}') } catch { setError(t('tl.invalidSchema')); return }
    try { JSON.parse(editing.headers || '{}') } catch { setError(t('tl.invalidHeaders')); return }
    try {
      if (editing.id) {
        await api(`/mcp/tools/${editing.id}`, { method: 'PUT', body: editing })
      } else {
        await api('/mcp/tools', { method: 'POST', body: editing })
      }
      setEditing(null)
      toast(t('tl.saved'))
      setData(await api('/mcp/tools'))
    } catch (err) {
      setError(err.message)
    }
  }

  async function remove(id) {
    await api(`/mcp/tools/${id}`, { method: 'DELETE' })
    toast(t('tl.deleted'))
    setData(await api('/mcp/tools'))
  }

  async function runTest() {
    setTestResult({ state: 'running' })
    let args
    try { args = JSON.parse(testArgs || '{}') } catch { setTestResult({ state: 'error', text: t('tl.argsInvalid') }); return }
    try {
      const r = await api(`/mcp/tools/${testing.id}/test`, { method: 'POST', body: { arguments: args } })
      setTestResult({ state: 'ok', text: JSON.stringify(r.result ?? r, null, 2) })
    } catch (err) {
      setTestResult({ state: 'error', text: err.message })
    }
  }

  const cloud = data?.cloud || []
  const devices = data?.devices || []

  return (
    <>
      <div className="page-head">
        <div>
          <h1 className="page-title">{t('tl.title')}</h1>
          <p className="page-sub">{t('tl.sub')}</p>
        </div>
        <button className="btn btn-primary" onClick={() => { setEditing({ ...EMPTY }); setError('') }}>
          <Plus size={16} />{t('tl.new')}
        </button>
      </div>

      <section className="card">
        <div className="card-head">
          <h2 className="card-title">{t('tl.cloudTitle')}</h2>
          <span className="card-note">{t('tl.cloudNote')}</span>
        </div>
        {!data ? (
          <div className="stack" style={{ gap: 14 }}>
            {Array.from({ length: 3 }).map((_, i) => <Skeleton key={i} h={16} w={i % 2 ? '58%' : '40%'} />)}
          </div>
        ) : cloud.length === 0 ? (
          <EmptyState
            icon={<Wrench size={24} />}
            title={t('tl.emptyTitle')}
            text={t('tl.emptyText')}
            action={
              <button className="btn btn-primary" onClick={() => setEditing({ ...EMPTY })}>
                <Plus size={16} />{t('tl.new')}
              </button>
            }
          />
        ) : (
          <div className="table-wrap">
            <table className="table">
              <thead>
                <tr>
                  <th>{t('tl.colName')}</th><th>{t('tl.colDescription')}</th><th>{t('tl.colKind')}</th>
                  <th>{t('tl.colEndpoint')}</th><th>{t('tl.colStatus')}</th>
                  <th style={{ textAlign: 'right' }}>{t('tl.colActions')}</th>
                </tr>
              </thead>
              <tbody>
                {cloud.map(tool => (
                  <tr key={tool.id}>
                    <td className="mono" style={{ fontWeight: 500 }}>{tool.name}</td>
                    <td className="dim">{tool.description || '—'}</td>
                    <td><Tag tone="idle">{tool.kind}</Tag></td>
                    <td className="mono dim" style={{ maxWidth: 220, overflow: 'hidden', textOverflow: 'ellipsis' }}>
                      {tool.endpoint || '—'}
                    </td>
                    <td>{tool.enabled ? <Tag tone="live">{t('common.enabled')}</Tag> : <Tag tone="idle">{t('common.disabled')}</Tag>}</td>
                    <td>
                      <div className="actions">
                        <button className="btn btn-ghost btn-sm" onClick={() => { setTesting(tool); setTestResult(null); setTestArgs('{}') }}>
                          <FloppyDisk size={14} />{t('common.test')}
                        </button>
                        <button className="btn btn-ghost btn-sm" onClick={() => { setEditing({ ...tool }); setError('') }}>
                          {t('common.edit')}
                        </button>
                        <button className="btn btn-ghost btn-sm" onClick={() => remove(tool.id)}
                          aria-label={t('common.deleteAria', { name: tool.name })}>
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

      <section className="card">
        <div className="card-head">
          <h2 className="card-title">{t('tl.deviceTitle')}</h2>
          <span className="card-note">{t('tl.deviceNote')}</span>
        </div>
        {devices.length === 0 ? (
          <EmptyState
            icon={<DeviceMobile size={24} />}
            title={t('tl.noDeviceTitle')}
            text={t('tl.noDeviceText')}
          />
        ) : (
          <div className="stack" style={{ gap: 20 }}>
            {devices.map(d => (
              <div key={d.device_id}>
                <div className="row-between" style={{ marginBottom: 8 }}>
                  <div className="row" style={{ gap: 8 }}>
                    <TerminalWindow size={16} />
                    <b>{d.name}</b>
                    <span className="mono dim">{d.mac}</span>
                  </div>
                  <Tag tone="live">{t('common.online')}</Tag>
                </div>
                <div className="row wrap" style={{ gap: 8 }}>
                  {d.tools.length === 0
                    ? <span className="dim">{t('tl.noTools')}</span>
                    : d.tools.map(tool => (
                      <span key={tool.name} className="badge badge-idle mono" title={tool.description}>{tool.name}</span>
                    ))}
                </div>
              </div>
            ))}
          </div>
        )}
      </section>

      {editing && (
        <Panel
          title={editing.id ? t('tl.editTitle') : t('tl.new')}
          onClose={() => setEditing(null)}
          footer={
            <>
              <button className="btn btn-ghost" onClick={() => setEditing(null)}>{t('common.cancel')}</button>
              <button className="btn btn-primary" onClick={save}>{t('common.save')}</button>
            </>
          }
        >
          <div className="field">
            <label htmlFor="t-name">{t('tl.name')}</label>
            <input id="t-name" className={`input mono${error ? ' input-invalid' : ''}`} value={editing.name}
              placeholder="weather.query" onChange={e => setEditing({ ...editing, name: e.target.value })} />
            <FieldError>{error}</FieldError>
          </div>
          <div className="field">
            <label htmlFor="t-desc">{t('tl.desc')}</label>
            <input id="t-desc" className="input" value={editing.description || ''}
              onChange={e => setEditing({ ...editing, description: e.target.value })} />
          </div>
          <div className="field">
            <label htmlFor="t-kind">{t('tl.kind')}</label>
            <select id="t-kind" className="select" value={editing.kind}
              onChange={e => setEditing({ ...editing, kind: e.target.value })}>
              <option value="http">{t('tl.kindHttp')}</option>
              <option value="builtin">{t('tl.kindBuiltin')}</option>
            </select>
          </div>
          {editing.kind === 'http' && (
            <div className="form-grid">
              <div className="field">
                <label htmlFor="t-endpoint">{t('tl.endpoint')}</label>
                <input id="t-endpoint" className="input mono" value={editing.endpoint || ''}
                  onChange={e => setEditing({ ...editing, endpoint: e.target.value })} />
              </div>
              <div className="field">
                <label htmlFor="t-method">{t('tl.method')}</label>
                <select id="t-method" className="select" value={editing.method}
                  onChange={e => setEditing({ ...editing, method: e.target.value })}>
                  <option>POST</option><option>GET</option>
                </select>
              </div>
            </div>
          )}
          <div className="field">
            <label htmlFor="t-schema">{t('tl.schema')}</label>
            <textarea id="t-schema" className="textarea mono" value={editing.input_schema}
              onChange={e => setEditing({ ...editing, input_schema: e.target.value })} />
          </div>
          <label className="checkbox">
            <input type="checkbox" checked={!!editing.enabled}
              onChange={e => setEditing({ ...editing, enabled: e.target.checked })} />
            {t('tl.enableTool')}
          </label>
        </Panel>
      )}

      {testing && (
        <Panel title={t('tl.testTitle')} description={testing.name} onClose={() => setTesting(null)}>
          <div className="field">
            <label htmlFor="t-args">{t('tl.args')}</label>
            <textarea id="t-args" className="textarea mono" value={testArgs}
              onChange={e => setTestArgs(e.target.value)} />
          </div>
          {testResult?.state === 'running' && <Skeleton h={64} />}
          {testResult?.state === 'error' && (
            <div className="notice notice-bad" style={{ marginBottom: 16 }}>{testResult.text}</div>
          )}
          {testResult?.state === 'ok' && (
            <div className="code" style={{ marginBottom: 16 }}>{testResult.text}</div>
          )}
          <button className="btn btn-primary" onClick={runTest}>{t('common.invoke')}</button>
        </Panel>
      )}
    </>
  )
}
