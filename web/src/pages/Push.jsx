import React, { useEffect, useMemo, useRef, useState } from 'react'
import { PaperPlaneTilt } from '@phosphor-icons/react'
import { Badge } from '@astryxdesign/core/Badge'
import { Button } from '@astryxdesign/core/Button'
import { Card } from '@astryxdesign/core/Card'
import { Grid } from '@astryxdesign/core/Grid'
import { VStack } from '@astryxdesign/core/Layout'
import { Table, proportional, useTablePagination } from '@astryxdesign/core/Table'
import { Text } from '@astryxdesign/core/Text'
import { TextArea } from '@astryxdesign/core/TextArea'
import { api } from '../api.js'
import { useApp } from '../App.jsx'
import { useI18n } from '../i18n/index.jsx'
import { EmptyState, PageHead, Segmented, Skeleton } from '../components/ui.jsx'
import DevicePicker from '../components/DevicePicker.jsx'

const PAGE_SIZE = 8

/* Show a human-readable excerpt instead of raw truncated JSON in the table. */
function payloadSummary(raw) {
  const s = String(raw ?? '')
  try {
    const o = JSON.parse(s)
    if (o && typeof o === 'object' && !Array.isArray(o)) {
      const main = o.text ?? o.message ?? o.status ?? o.command ?? o.action ?? o.content
      if (main != null) return String(main)
      const k = Object.keys(o)[0]
      if (k) return `${k}: ${String(o[k])}`
    }
  } catch { /* custom payload is not JSON */ }
  return s.replace(/\s+/g, ' ').trim()
}

export default function Push() {
  const { toast } = useApp()
  const { t } = useI18n()
  const [devices, setDevices] = useState(null)
  const [history, setHistory] = useState(null)
  const [targets, setTargets] = useState([])
  const [type, setType] = useState('notify')
  const [payload, setPayload] = useState('')
  const [error, setError] = useState('')
  const [sending, setSending] = useState(false)
  const [page, setPage] = useState(1)
  const autoPayload = useRef(null)

  const types = useMemo(() => [
    { value: 'notify', label: t('ps.typeNotify'), payload: t('ps.payloadNotify') },
    { value: 'alert', label: t('ps.typeAlert'), payload: t('ps.payloadAlert') },
    { value: 'system', label: t('ps.typeSystem'), payload: t('ps.payloadSystem') },
    { value: 'custom', label: t('ps.typeCustom'), payload: t('ps.payloadCustom') },
  ], [t])

  /* keep the sample payload in sync with the locale, but never clobber edits */
  useEffect(() => {
    setPayload(prev => {
      if (prev && prev !== autoPayload.current) return prev
      const next = types.find(x => x.value === type)?.payload ?? types[0].payload
      autoPayload.current = next
      return next
    })
  }, [types, type])

  useEffect(() => {
    let alive = true
    const pull = () => {
      api('/devices').then(d => alive && setDevices(d)).catch(() => {})
      api('/push').then(h => alive && setHistory(h)).catch(() => {})
    }
    pull()
    const timer = setInterval(pull, 8000)
    return () => { alive = false; clearInterval(timer) }
  }, [])

  function changeType(v) {
    setType(v)
    const next = types.find(x => x.value === v)?.payload ?? ''
    autoPayload.current = next
    setPayload(next)
    setError('')
  }

  async function send(e) {
    e.preventDefault()
    setError('')
    try { JSON.parse(payload) } catch { setError(t('ps.invalidJson')); return }
    const valid = targets.filter(id => (devices || []).some(d => d.id === id))
    const ids = valid.length ? valid : [0]
    setSending(true)
    try {
      let delivered = 0
      const failures = []
      for (const id of ids) {
        try {
          const r = await api('/push', { method: 'POST', body: { device_id: id, type, payload } })
          if (r.status === 'delivered') delivered++
        } catch (err) {
          failures.push(err.message)
        }
      }
      try { setHistory(await api('/push')) } catch { /* keep previous history */ }
      if (failures.length) setError(t('ps.partialError', { msg: failures[0] }))
      if (ids.length > 1) toast(t('ps.sentSummary', { ok: delivered, total: ids.length }))
      else if (delivered > 0) toast(t('ps.delivered'))
      else if (!failures.length) toast(t('ps.queued'))
    } finally {
      setSending(false)
    }
  }

  const online = (devices || []).filter(d => d.online).length
  const nameOf = id => (devices || []).find(d => d.id === id)?.name || `#${id}`
  const rows = history || []
  const pagination = useTablePagination({
    page,
    onPageChange: setPage,
    totalItems: rows.length,
    pageSize: PAGE_SIZE,
    variant: 'compact',
    size: 'sm',
    position: 'below',
  })
  const pageRows = rows.slice((page - 1) * PAGE_SIZE, page * PAGE_SIZE)

  /* A newly sent push inserts a row at the top; always show the newest page. */
  useEffect(() => { setPage(1) }, [rows.length])

  const columns = useMemo(() => [
    { key: 'type', header: t('ps.colType'), width: proportional(0.9, { minWidth: 68 }), renderCell: m => <Badge variant="neutral" label={m.type} /> },
    { key: 'target', header: t('ps.colTarget'), width: proportional(1.2, { minWidth: 84 }), renderCell: m => <Text type="supporting" color="secondary">{m.device_id ? nameOf(m.device_id) : t('ps.broadcast')}</Text> },
    { key: 'payload', header: t('ps.colContent'), width: proportional(2.2, { minWidth: 150 }), renderCell: m => <Text type="code" maxLines={1} color="secondary" hasTruncateTooltip>{payloadSummary(m.payload)}</Text> },
    {
      key: 'status', header: t('ps.colStatus'), width: proportional(1, { minWidth: 78 }),
      renderCell: m => m.status === 'delivered'
        ? <Badge variant="success" label={t('ps.statusDelivered')} />
        : <Badge variant="warning" label={t('ps.statusPending')} />,
    },
  ], [t, devices])

  return (
    <VStack gap={6}>
      <PageHead
        title={t('ps.title')}
        subtitle={t('ps.sub')}
        note={t('ps.onlineCount', { n: online })}
      />

      <Grid columns={{ minWidth: 380, max: 2 }} gap={4}>
        <form onSubmit={send}>
          <Card padding={5}>
            <VStack gap={4}>
              <Text weight="semibold" size="lg">{t('ps.targetTitle')}</Text>
              {!devices ? <Skeleton h={44} /> : (
                <VStack gap={2}>
                  <DevicePicker devices={devices} value={targets} onChange={setTargets} />
                  <Text type="supporting" color="secondary">{t('ps.targetHelp')}</Text>
                </VStack>
              )}

              <Text weight="semibold" size="lg">{t('ps.typeTitle')}</Text>
              <Segmented value={type} onChange={changeType} options={types.map(x => ({ value: x.value, label: x.label }))} />

              <TextArea
                label={t('ps.payloadLabel')}
                value={payload}
                onChange={v => { setPayload(v); setError('') }}
                status={error ? { type: 'error', message: error } : undefined}
                rows={5}
              />

              <Button
                type="submit"
                variant="primary"
                width="100%"
                isLoading={sending}
                icon={<PaperPlaneTilt size={16} weight="fill" />}
                label={sending ? t('ps.sending')
                  : targets.length > 1 ? t('ps.sendToCount', { n: targets.length })
                  : targets.length === 1 ? t('ps.sendTo', { id: targets[0] })
                  : t('ps.broadcastAction')}
              />
            </VStack>
          </Card>
        </form>

        <Card padding={5}>
          <VStack gap={4}>
            <VStack gap={1}>
              <Text weight="semibold" size="lg">{t('ps.historyTitle')}</Text>
              <Text type="supporting" color="secondary">
                {history ? t('ps.historyNote', { n: history.length }) : t('ps.historyLoading')}
              </Text>
            </VStack>
            {!history ? (
              <VStack gap={3}>
                {Array.from({ length: 4 }).map((_, i) => <Skeleton key={i} h={14} w={i % 2 ? '70%' : '50%'} />)}
              </VStack>
            ) : history.length === 0 ? (
              <EmptyState title={t('ps.emptyTitle')} text={t('ps.emptyText')} />
            ) : (
              <Table
                data={pageRows}
                columns={columns}
                idKey="id"
                density="compact"
                hasHover
                textOverflow="truncate"
                plugins={{ pagination }}
              />
            )}
          </VStack>
        </Card>
      </Grid>
    </VStack>
  )
}
