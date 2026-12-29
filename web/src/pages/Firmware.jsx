import React, { useEffect, useMemo, useState } from 'react'
import { Plus, Trash } from '@phosphor-icons/react'
import { Button } from '@astryxdesign/core/Button'
import { Card } from '@astryxdesign/core/Card'
import { CheckboxInput } from '@astryxdesign/core/CheckboxInput'
import { HStack, VStack } from '@astryxdesign/core/Layout'
import { Table } from '@astryxdesign/core/Table'
import { Text } from '@astryxdesign/core/Text'
import { TextInput } from '@astryxdesign/core/TextInput'
import { api } from '../api.js'
import { useApp } from '../App.jsx'
import { useI18n } from '../i18n/index.jsx'
import Panel from '../components/Panel.jsx'
import { EmptyState, PageHead, Skeleton, Tag } from '../components/ui.jsx'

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

  const columns = useMemo(() => [
    { key: 'board', header: t('fw.colBoard'), renderCell: f => <Text weight="semibold">{f.board}</Text> },
    { key: 'version', header: t('fw.colVersion'), renderCell: f => <Text type="code">{f.version}</Text> },
    { key: 'url', header: t('fw.colUrl'), renderCell: f => <Text type="code" color="secondary" maxLines={1}>{f.url}</Text> },
    {
      key: 'policy', header: t('fw.colPolicy'),
      renderCell: f => f.force ? <Tag tone="warn">{t('fw.force')}</Tag> : <Tag tone="idle">{t('fw.newerOnly')}</Tag>,
    },
    { key: 'created', header: t('fw.colCreated'), renderCell: f => <Text type="supporting" color="secondary">{new Date(f.created_at).toLocaleString(dateLocale)}</Text> },
    {
      key: 'actions', header: t('fw.colActions'), align: 'end',
      renderCell: f => (
        <HStack justify="end">
          <Button label={t('common.deleteAria', { name: `${f.board} ${f.version}` })} variant="ghost" size="sm" isIconOnly icon={<Trash size={14} />} onClick={() => remove(f.id)} />
        </HStack>
      ),
    },
  ], [t, dateLocale])

  return (
    <VStack gap={6}>
      <PageHead
        title={t('fw.title')}
        subtitle={t('fw.sub')}
        action={<Button label={t('fw.publish')} variant="primary" icon={<Plus size={16} />} onClick={() => { setEditing({ ...EMPTY }); setError('') }} />}
      />

      <Card padding={5}>
        {!items ? (
          <VStack gap={3}>
            {Array.from({ length: 3 }).map((_, i) => <Skeleton key={i} h={16} w={i % 2 ? '58%' : '40%'} />)}
          </VStack>
        ) : items.length === 0 ? (
          <EmptyState
            title={t('fw.emptyTitle')}
            text={t('fw.emptyText')}
            action={<Button label={t('fw.publish')} variant="primary" icon={<Plus size={16} />} onClick={() => setEditing({ ...EMPTY })} />}
          />
        ) : (
          <Table data={items} columns={columns} idKey="id" hasHover density="compact" />
        )}
      </Card>

      {editing && (
        <Panel
          title={t('fw.publishTitle')}
          description={t('fw.publishDesc')}
          onClose={() => setEditing(null)}
          footer={
            <>
              <Button label={t('common.cancel')} variant="ghost" onClick={() => setEditing(null)} />
              <Button label={t('common.publish')} variant="primary" onClick={save} />
            </>
          }
        >
          <VStack gap={4}>
            <TextInput
              label={t('fw.board')}
              placeholder="breadboard"
              value={editing.board}
              onChange={v => setEditing({ ...editing, board: v })}
              status={error ? { type: 'error', message: error } : undefined}
            />
            <TextInput
              label={t('fw.version')}
              placeholder="1.2.0"
              value={editing.version}
              onChange={v => setEditing({ ...editing, version: v })}
            />
            <TextInput
              label={t('fw.url')}
              placeholder="https://cdn.example.com/breadboard/1.2.0.bin"
              value={editing.url}
              onChange={v => setEditing({ ...editing, url: v })}
            />
            <CheckboxInput
              label={t('fw.forceLabel')}
              value={!!editing.force}
              onChange={checked => setEditing({ ...editing, force: checked })}
            />
          </VStack>
        </Panel>
      )}
    </VStack>
  )
}
