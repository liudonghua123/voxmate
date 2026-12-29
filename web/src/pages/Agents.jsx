import React, { useEffect, useMemo, useState } from 'react'
import { Plus, Trash } from '@phosphor-icons/react'
import { Button } from '@astryxdesign/core/Button'
import { Card } from '@astryxdesign/core/Card'
import { CheckboxInput } from '@astryxdesign/core/CheckboxInput'
import { HStack, VStack } from '@astryxdesign/core/Layout'
import { Selector } from '@astryxdesign/core/Selector'
import { Table } from '@astryxdesign/core/Table'
import { Text } from '@astryxdesign/core/Text'
import { TextArea } from '@astryxdesign/core/TextArea'
import { TextInput } from '@astryxdesign/core/TextInput'
import { api } from '../api.js'
import { useApp } from '../App.jsx'
import { useI18n } from '../i18n/index.jsx'
import Panel from '../components/Panel.jsx'
import { EmptyState, PageHead, Skeleton, Tag } from '../components/ui.jsx'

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

  const columns = useMemo(() => [
    { key: 'name', header: t('ag.colName'), renderCell: a => <Text weight="semibold">{a.name}</Text> },
    { key: 'description', header: t('ag.colDescription'), renderCell: a => <Text color="secondary">{a.description || '—'}</Text> },
    { key: 'llm_model', header: t('ag.colModel'), renderCell: a => <Text type="code" color="secondary">{a.llm_model || t('ag.serverDefault')}</Text> },
    { key: 'voice', header: t('ag.colVoice'), renderCell: a => <Text color="secondary">{a.voice}</Text> },
    { key: 'language', header: t('ag.colLanguage'), renderCell: a => <Tag tone="idle">{a.language}</Tag> },
    {
      key: 'actions', header: t('ag.colActions'), align: 'end',
      renderCell: a => (
        <HStack gap={1} justify="end">
          <Button label={t('common.edit')} variant="ghost" size="sm" onClick={() => { setEditing({ ...a }); setError('') }} />
          <Button label={t('common.deleteAria', { name: a.name })} variant="ghost" size="sm" isIconOnly icon={<Trash size={14} />} onClick={() => remove(a.id)} />
        </HStack>
      ),
    },
  ], [t])

  return (
    <VStack gap={6}>
      <PageHead
        title={t('ag.title')}
        subtitle={t('ag.sub')}
        action={<Button label={t('ag.new')} variant="primary" icon={<Plus size={16} />} onClick={() => { setEditing({ ...EMPTY }); setError('') }} />}
      />

      <Card padding={5}>
        {!agents ? (
          <VStack gap={3}>
            {Array.from({ length: 3 }).map((_, i) => <Skeleton key={i} h={16} w={i % 2 ? '58%' : '40%'} />)}
          </VStack>
        ) : agents.length === 0 ? (
          <EmptyState
            title={t('ag.emptyTitle')}
            text={t('ag.emptyText')}
            action={<Button label={t('ag.new')} variant="primary" icon={<Plus size={16} />} onClick={() => setEditing({ ...EMPTY })} />}
          />
        ) : (
          <Table data={agents} columns={columns} idKey="id" hasHover density="compact" />
        )}
      </Card>

      {editing && (
        <Panel
          title={editing.id ? t('ag.editTitle') : t('ag.newTitle')}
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
              label={t('ag.name')}
              value={editing.name || ''}
              onChange={v => setEditing({ ...editing, name: v })}
              status={error ? { type: 'error', message: error } : undefined}
            />
            <TextInput
              label={t('ag.description')}
              value={editing.description || ''}
              onChange={v => setEditing({ ...editing, description: v })}
            />
            <TextArea
              label={t('ag.prompt')}
              description={t('ag.promptHelp')}
              value={editing.system_prompt || ''}
              onChange={v => setEditing({ ...editing, system_prompt: v })}
              rows={5}
            />
            <HStack gap={3} wrap="wrap">
              <TextInput
                label={t('ag.model')}
                placeholder={t('ag.modelPlaceholder')}
                value={editing.llm_model || ''}
                onChange={v => setEditing({ ...editing, llm_model: v })}
              />
              <Selector
                label={t('ag.voice')}
                value={editing.voice}
                onChange={v => setEditing({ ...editing, voice: v || 'alloy' })}
                options={[
                  { value: 'alloy', label: 'alloy' },
                  { value: 'nova', label: 'nova' },
                  { value: 'shimmer', label: 'shimmer' },
                  { value: 'xiaozhi', label: t('ag.voiceXiaozhi') },
                ]}
              />
            </HStack>
            <Selector
              label={t('ag.language')}
              value={editing.language}
              onChange={v => setEditing({ ...editing, language: v || 'zh-CN' })}
              options={[
                { value: 'zh-CN', label: '中文' },
                { value: 'en-US', label: 'English' },
                { value: 'ja-JP', label: '日本語' },
              ]}
            />
            <CheckboxInput
              label={t('ag.memory')}
              value={!!editing.memory}
              onChange={checked => setEditing({ ...editing, memory: checked })}
            />
          </VStack>
        </Panel>
      )}
    </VStack>
  )
}
