import React, { useEffect, useMemo, useState } from 'react'
import { ChatCircleText, Info, PencilSimple, Trash } from '@phosphor-icons/react'
import { AlertDialog } from '@astryxdesign/core/AlertDialog'
import { Button } from '@astryxdesign/core/Button'
import { Card } from '@astryxdesign/core/Card'
import { HStack, VStack } from '@astryxdesign/core/Layout'
import { Selector } from '@astryxdesign/core/Selector'
import { Table } from '@astryxdesign/core/Table'
import { Text } from '@astryxdesign/core/Text'
import { TextInput } from '@astryxdesign/core/TextInput'
import { api } from '../api.js'
import { useApp } from '../App.jsx'
import { useI18n } from '../i18n/index.jsx'
import DeviceInspector from '../components/DeviceInspector.jsx'
import Panel from '../components/Panel.jsx'
import { EmptyState, LiveBadge, PageHead, Skeleton, Tag } from '../components/ui.jsx'

export default function Devices() {
  const { toast } = useApp()
  const { t, dateLocale } = useI18n()
  const [devices, setDevices] = useState(null)
  const [agents, setAgents] = useState([])
  const [code, setCode] = useState('')
  const [bindError, setBindError] = useState('')
  const [editing, setEditing] = useState(null)
  const [convs, setConvs] = useState(null)
  const [inspect, setInspect] = useState(null)
  const [pendingDelete, setPendingDelete] = useState(null)

  useEffect(() => {
    let alive = true
    const pull = () => {
      api('/devices').then(d => alive && setDevices(d)).catch(() => {})
      api('/agents').then(a => alive && setAgents(a)).catch(() => {})
    }
    pull()
    const timer = setInterval(pull, 8000)
    return () => { alive = false; clearInterval(timer) }
  }, [])

  async function bind(e) {
    e.preventDefault()
    setBindError('')
    if (!/^\d{6}$/.test(code)) {
      setBindError(t('dev.codeInvalid'))
      return
    }
    try {
      await api('/devices/bind', { method: 'POST', body: { code } })
      setCode('')
      toast(t('dev.bound'))
      const d = await api('/devices'); setDevices(d)
    } catch (err) {
      setBindError(err.message)
    }
  }

  async function saveEdit(e) {
    e.preventDefault()
    await api(`/devices/${editing.id}`, {
      method: 'PUT',
      body: { name: editing.name, agent_id: editing.agent_id || null },
    })
    setEditing(null)
    toast(t('dev.updated'))
    setDevices(await api('/devices'))
  }

  async function doDelete() {
    await api(`/devices/${pendingDelete.id}`, { method: 'DELETE' })
    setPendingDelete(null)
    toast(t('dev.deleted'))
    setDevices(await api('/devices'))
  }

  async function openConversations(id) {
    const items = await api(`/devices/${id}/conversations`)
    setConvs({ id, items: items.reverse() })
  }

  const columns = useMemo(() => [
    { key: 'online', header: t('dev.colStatus'), renderCell: d => <LiveBadge online={d.online} /> },
    { key: 'name', header: t('dev.colName'), renderCell: d => <Text weight="semibold">{d.name}</Text> },
    { key: 'mac', header: t('dev.colMac'), renderCell: d => <Text type="code" color="secondary" textWrap="nowrap">{d.mac}</Text> },
    { key: 'board', header: t('dev.colBoard'), renderCell: d => <Text color="secondary">{d.board || '—'}</Text> },
    { key: 'firmware', header: t('dev.colFirmware'), renderCell: d => <Text type="code" color="secondary">{d.firmware || '—'}</Text> },
    { key: 'agent', header: t('dev.colAgent'), renderCell: d => d.agent?.name ? <Text>{d.agent.name}</Text> : <Text color="secondary">{t('common.unbound')}</Text> },
    { key: 'last_seen', header: t('dev.colLastSeen'), renderCell: d => <Text type="supporting" color="secondary">{d.last_seen_at ? new Date(d.last_seen_at).toLocaleString(dateLocale) : '—'}</Text> },
    {
      key: 'actions', header: t('dev.colActions'), align: 'end',
      renderCell: d => (
        <HStack gap={1} justify="end">
          <Button label={t('common.edit')} variant="ghost" size="sm" icon={<PencilSimple size={14} />} onClick={() => setEditing({ ...d })} />
          <Button label={t('dev.inspect')} variant="ghost" size="sm" isIconOnly icon={<Info size={14} />} onClick={() => setInspect(d)} />
          <Button label={t('dev.chat')} variant="ghost" size="sm" icon={<ChatCircleText size={14} />} onClick={() => openConversations(d.id)} />
          <Button label={t('common.deleteAria', { name: d.name })} variant="ghost" size="sm" isIconOnly icon={<Trash size={14} />} onClick={() => setPendingDelete(d)} />
        </HStack>
      ),
    },
  ], [t, dateLocale])

  return (
    <VStack gap={6}>
      <PageHead
        title={t('dev.title')}
        subtitle={t('dev.sub')}
        note={devices ? t('dev.count', { n: devices.length }) : t('common.loading')}
      />

      <Card padding={5}>
        <VStack gap={4}>
          <VStack gap={1}>
            <Text weight="semibold" size="lg">{t('dev.bindTitle')}</Text>
            <Text type="supporting" color="secondary">{t('dev.bindNote')}</Text>
          </VStack>
          <form onSubmit={bind}>
            <HStack gap={3} vAlign="start" wrap="wrap">
              <TextInput
                label={t('dev.codeLabel')}
                value={code}
                inputMode="numeric"
                placeholder={t('dev.codePlaceholder')}
                onChange={v => { setCode(v.replace(/\D/g, '')); setBindError('') }}
                status={bindError ? { type: 'error', message: bindError } : undefined}
                width={220}
              />
              <Button label={t('dev.bind')} type="submit" variant="primary" isDisabled={code.length !== 6} />
            </HStack>
          </form>
        </VStack>
      </Card>

      <Card padding={5}>
        <VStack gap={4}>
          <Text weight="semibold" size="lg">{t('dev.listTitle')}</Text>
          {!devices ? (
            <VStack gap={3}>
              {Array.from({ length: 4 }).map((_, i) => <Skeleton key={i} h={16} w={i % 2 ? '62%' : '48%'} />)}
            </VStack>
          ) : devices.length === 0 ? (
            <EmptyState title={t('dev.emptyTitle')} text={t('dev.emptyText')} />
          ) : (
            <Table data={devices} columns={columns} idKey="id" hasHover density="compact" textOverflow="truncate" />
          )}
        </VStack>
      </Card>

      {inspect && <DeviceInspector device={inspect} onClose={() => setInspect(null)} />}

      {editing && (
        <Panel
          title={t('dev.editTitle')}
          description={editing.mac}
          onClose={() => setEditing(null)}
          footer={
            <>
              <Button label={t('common.cancel')} variant="ghost" onClick={() => setEditing(null)} />
              <Button label={t('common.save')} variant="primary" onClick={saveEdit} />
            </>
          }
        >
          <form onSubmit={saveEdit}>
            <VStack gap={4}>
              <TextInput
                label={t('dev.editName')}
                value={editing.name || ''}
                onChange={v => setEditing({ ...editing, name: v })}
              />
              <Selector
                label={t('dev.editAgent')}
                description={t('dev.editAgentHelp')}
                value={editing.agent_id ? String(editing.agent_id) : ''}
                onChange={v => setEditing({ ...editing, agent_id: v ? Number(v) : null })}
                options={[
                  { value: '', label: t('common.unbound') },
                  ...agents.map(a => ({ value: String(a.id), label: a.name })),
                ]}
              />
            </VStack>
          </form>
        </Panel>
      )}

      <AlertDialog
        isOpen={!!pendingDelete}
        onOpenChange={open => { if (!open) setPendingDelete(null) }}
        title={t('dev.deleteTitle')}
        description={pendingDelete ? `${t('dev.deleteWarn')} · ${pendingDelete.name} (${pendingDelete.mac})` : ''}
        actionLabel={t('dev.deleteConfirm')}
        cancelLabel={t('common.cancel')}
        onAction={doDelete}
      />

      {convs && (
        <Panel title={t('dev.convTitle')} description={t('dev.convCount', { n: convs.items.length })} onClose={() => setConvs(null)}>
          {convs.items.length === 0 ? (
            <Text color="secondary">{t('dev.convEmpty')}</Text>
          ) : (
            <VStack gap={4}>
              {convs.items.map(m => (
                <VStack key={m.id} gap={1}>
                  <Tag tone={m.role === 'user' ? 'idle' : 'live'}>
                    {m.role === 'user' ? t('dev.roleUser') : t('dev.roleAssistant')}
                  </Tag>
                  <Text>{m.content}</Text>
                </VStack>
              ))}
            </VStack>
          )}
        </Panel>
      )}
    </VStack>
  )
}
