import React, { useEffect, useMemo, useState } from 'react'
import { Plus, Trash } from '@phosphor-icons/react'
import { Badge } from '@astryxdesign/core/Badge'
import { Banner } from '@astryxdesign/core/Banner'
import { Button } from '@astryxdesign/core/Button'
import { Card } from '@astryxdesign/core/Card'
import { CheckboxInput } from '@astryxdesign/core/CheckboxInput'
import { HStack, VStack } from '@astryxdesign/core/Layout'
import { Selector } from '@astryxdesign/core/Selector'
import { Table } from '@astryxdesign/core/Table'
import { Text } from '@astryxdesign/core/Text'
import { TextArea } from '@astryxdesign/core/TextArea'
import { TextInput } from '@astryxdesign/core/TextInput'
import { Token } from '@astryxdesign/core/Token'
import { api } from '../api.js'
import { useApp } from '../App.jsx'
import { useI18n } from '../i18n/index.jsx'
import Panel from '../components/Panel.jsx'
import { EmptyState, PageHead, Skeleton } from '../components/ui.jsx'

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

  const columns = useMemo(() => [
    { key: 'name', header: t('tl.colName'), renderCell: tool => <Text type="code" weight="semibold">{tool.name}</Text> },
    { key: 'description', header: t('tl.colDescription'), renderCell: tool => <Text color="secondary">{tool.description || '—'}</Text> },
    { key: 'kind', header: t('tl.colKind'), renderCell: tool => <Badge variant="neutral" label={tool.kind} /> },
    { key: 'endpoint', header: t('tl.colEndpoint'), renderCell: tool => <Text type="code" color="secondary" maxLines={1}>{tool.endpoint || '—'}</Text> },
    {
      key: 'enabled', header: t('tl.colStatus'),
      renderCell: tool => tool.enabled
        ? <Badge variant="success" label={t('common.enabled')} />
        : <Badge variant="neutral" label={t('common.disabled')} />,
    },
    {
      key: 'actions', header: t('tl.colActions'), align: 'end',
      renderCell: tool => (
        <HStack gap={1} justify="end">
          <Button label={t('common.test')} variant="ghost" size="sm" onClick={() => { setTesting(tool); setTestResult(null); setTestArgs('{}') }} />
          <Button label={t('common.edit')} variant="ghost" size="sm" onClick={() => { setEditing({ ...tool }); setError('') }} />
          <Button label={t('common.deleteAria', { name: tool.name })} variant="ghost" size="sm" isIconOnly icon={<Trash size={14} />} onClick={() => remove(tool.id)} />
        </HStack>
      ),
    },
  ], [t])

  return (
    <VStack gap={6}>
      <PageHead
        title={t('tl.title')}
        subtitle={t('tl.sub')}
        action={<Button label={t('tl.new')} variant="primary" icon={<Plus size={16} />} onClick={() => { setEditing({ ...EMPTY }); setError('') }} />}
      />

      <Card padding={5}>
        <VStack gap={4}>
          <VStack gap={1}>
            <Text weight="semibold" size="lg">{t('tl.cloudTitle')}</Text>
            <Text type="supporting" color="secondary">{t('tl.cloudNote')}</Text>
          </VStack>
          {!data ? (
            <VStack gap={3}>
              {Array.from({ length: 3 }).map((_, i) => <Skeleton key={i} h={16} w={i % 2 ? '58%' : '40%'} />)}
            </VStack>
          ) : cloud.length === 0 ? (
            <EmptyState
              title={t('tl.emptyTitle')}
              text={t('tl.emptyText')}
              action={<Button label={t('tl.new')} variant="primary" icon={<Plus size={16} />} onClick={() => setEditing({ ...EMPTY })} />}
            />
          ) : (
            <Table data={cloud} columns={columns} idKey="id" hasHover density="compact" />
          )}
        </VStack>
      </Card>

      <Card padding={5}>
        <VStack gap={4}>
          <VStack gap={1}>
            <Text weight="semibold" size="lg">{t('tl.deviceTitle')}</Text>
            <Text type="supporting" color="secondary">{t('tl.deviceNote')}</Text>
          </VStack>
          {devices.length === 0 ? (
            <EmptyState title={t('tl.noDeviceTitle')} text={t('tl.noDeviceText')} />
          ) : (
            <VStack gap={4}>
              {devices.map(d => (
                <VStack key={d.device_id} gap={2}>
                  <HStack gap={2} vAlign="center" justify="between">
                    <HStack gap={2} vAlign="center">
                      <Text weight="semibold">{d.name}</Text>
                      <Text type="code" color="secondary">{d.mac}</Text>
                    </HStack>
                    <Badge variant="success" label={t('common.online')} />
                  </HStack>
                  {d.tools.length === 0
                    ? <Text color="secondary">{t('tl.noTools')}</Text>
                    : <HStack gap={1} wrap="wrap">
                      {d.tools.map(tool => <Token key={tool.name} label={tool.name} />)}
                    </HStack>}
                </VStack>
              ))}
            </VStack>
          )}
        </VStack>
      </Card>

      {editing && (
        <Panel
          title={editing.id ? t('tl.editTitle') : t('tl.new')}
          onClose={() => setEditing(null)}
          footer={
            <>
              <Button label={t('common.cancel')} variant="ghost" onClick={() => setEditing(null)} />
              <Button label={t('common.save')} variant="primary" onClick={save} />
            </>
          }
        >
          <VStack gap={4}>
            <TextInput
              label={t('tl.name')}
              placeholder="weather.query"
              value={editing.name || ''}
              onChange={v => setEditing({ ...editing, name: v })}
              status={error ? { type: 'error', message: error } : undefined}
            />
            <TextInput
              label={t('tl.desc')}
              value={editing.description || ''}
              onChange={v => setEditing({ ...editing, description: v })}
            />
            <Selector
              label={t('tl.kind')}
              value={editing.kind}
              onChange={v => setEditing({ ...editing, kind: v || 'http' })}
              options={[
                { value: 'http', label: t('tl.kindHttp') },
                { value: 'builtin', label: t('tl.kindBuiltin') },
              ]}
            />
            {editing.kind === 'http' && (
              <HStack gap={3} wrap="wrap">
                <TextInput
                  label={t('tl.endpoint')}
                  value={editing.endpoint || ''}
                  onChange={v => setEditing({ ...editing, endpoint: v })}
                />
                <Selector
                  label={t('tl.method')}
                  value={editing.method}
                  onChange={v => setEditing({ ...editing, method: v || 'POST' })}
                  options={[{ value: 'POST', label: 'POST' }, { value: 'GET', label: 'GET' }]}
                />
              </HStack>
            )}
            <TextArea
              label={t('tl.schema')}
              value={editing.input_schema || ''}
              onChange={v => setEditing({ ...editing, input_schema: v })}
            />
            <TextArea
              label={t('tl.headers')}
              value={editing.headers || '{}'}
              onChange={v => setEditing({ ...editing, headers: v })}
            />
            <CheckboxInput
              label={t('tl.enableTool')}
              value={!!editing.enabled}
              onChange={checked => setEditing({ ...editing, enabled: checked })}
            />
          </VStack>
        </Panel>
      )}

      {testing && (
        <Panel title={t('tl.testTitle')} description={testing.name} onClose={() => setTesting(null)}>
          <VStack gap={4}>
            <TextArea label={t('tl.args')} value={testArgs} onChange={setTestArgs} />
            {testResult?.state === 'running' && <Skeleton h={64} />}
            {testResult?.state === 'error' && <Banner status="error" title={testResult.text} container="card" collapsible={false} />}
            {testResult?.state === 'ok' && (
              <Card variant="muted" padding={3}>
                <Text type="code">{testResult.text}</Text>
              </Card>
            )}
            <Button label={t('common.invoke')} variant="primary" onClick={runTest} />
          </VStack>
        </Panel>
      )}
    </VStack>
  )
}
