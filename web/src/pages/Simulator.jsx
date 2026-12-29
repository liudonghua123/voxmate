import React, { useCallback, useEffect, useRef, useState } from 'react'
import { ArrowsClockwise, Microphone, PaperPlaneTilt, Plus, Stop, Trash, X } from '@phosphor-icons/react'
import { Button } from '@astryxdesign/core/Button'
import { Card } from '@astryxdesign/core/Card'
import { Grid } from '@astryxdesign/core/Grid'
import { HStack, VStack } from '@astryxdesign/core/Layout'
import { SelectableCard } from '@astryxdesign/core/SelectableCard'
import { SelectableCardGroup } from '@astryxdesign/core/SelectableCardGroup'
import { Text } from '@astryxdesign/core/Text'
import { TextInput } from '@astryxdesign/core/TextInput'
import { api, getToken } from '../api.js'
import { useApp } from '../App.jsx'
import { useI18n } from '../i18n/index.jsx'
import Panel from '../components/Panel.jsx'
import { EmptyState, PageHead, Skeleton } from '../components/ui.jsx'

const EMPTY = { label: '', board: 'voxmate-sim', firmware: '1.0.0-sim' }

export default function Simulator() {
  const { toast } = useApp()
  const { t } = useI18n()
  const [items, setItems] = useState(null)
  const [selected, setSelected] = useState(null)
  const [events, setEvents] = useState([])
  const [creating, setCreating] = useState(false)
  const [form, setForm] = useState(EMPTY)
  const [error, setError] = useState('')
  const [sayText, setSayText] = useState('')
  const logRef = useRef(null)

  const refresh = useCallback(async () => {
    try {
      const data = await api('/simulator')
      setItems(data.devices)
      setSelected(prev => {
        if (!prev) return data.devices[0]?.id ?? null
        return data.devices.some(d => d.id === prev) ? prev : (data.devices[0]?.id ?? null)
      })
    } catch { /* transient */ }
  }, [])

  useEffect(() => {
    refresh()
    const timer = setInterval(refresh, 3000)
    return () => clearInterval(timer)
  }, [refresh])

  // Stream live firmware telemetry via fetch (keeps Bearer auth header).
  useEffect(() => {
    if (!selected) { setEvents([]); return }
    const ctrl = new AbortController()
    setEvents([])
    ;(async () => {
      try {
        const resp = await fetch(`/api/v1/simulator/${selected}/events`, {
          headers: { Authorization: `Bearer ${getToken()}` },
          signal: ctrl.signal,
        })
        if (!resp.ok || !resp.body) return
        const reader = resp.body.getReader()
        const dec = new TextDecoder()
        let buf = ''
        while (true) {
          const { done, value } = await reader.read()
          if (done) break
          buf += dec.decode(value, { stream: true })
          const parts = buf.split('\n\n')
          buf = parts.pop() || ''
          for (const part of parts) {
            const line = part.split('\n').find(l => l.startsWith('data: '))
            if (!line) continue
            try {
              const ev = JSON.parse(line.slice(6))
              setEvents(prev => [...prev.slice(-150), ev])
            } catch { /* ignore */ }
          }
        }
      } catch { /* aborted or offline */ }
    })()
    return () => ctrl.abort()
  }, [selected])

  useEffect(() => {
    if (logRef.current) logRef.current.scrollTop = logRef.current.scrollHeight
  }, [events])

  async function create() {
    setError('')
    try {
      const created = await api('/simulator', { method: 'POST', body: form })
      setCreating(false)
      setForm(EMPTY)
      toast(t('sim.created'))
      setSelected(created.id)
      await refresh()
    } catch (err) {
      setError(err.message)
    }
  }

  async function command(cmd, text) {
    if (!selected) return
    try {
      await api(`/simulator/${selected}/command`, { method: 'POST', body: { command: cmd, text } })
      if (cmd === 'say') {
        setSayText('')
        toast(t('sim.commandSent'))
      }
      await refresh()
    } catch (err) {
      toast(err.message, 'error')
    }
  }

  async function remove() {
    if (!selected) return
    await api(`/simulator/${selected}`, { method: 'DELETE' })
    toast(t('sim.removed'))
    setSelected(null)
    await refresh()
  }

  const active = items?.find(d => d.id === selected) || null

  return (
    <VStack gap={6}>
      <PageHead
        title={t('sim.title')}
        subtitle={t('sim.subtitle')}
        action={<Button label={t('sim.create')} variant="primary" icon={<Plus size={16} />} onClick={() => { setCreating(true); setForm(EMPTY); setError('') }} />}
      />

      <Grid columns={{ minWidth: 360, max: 2 }} gap={4}>
        <VStack gap={3}>
          {!items ? (
            <Card padding={4}>
              <VStack gap={3}>
                {Array.from({ length: 3 }).map((_, i) => <Skeleton key={i} h={64} />)}
              </VStack>
            </Card>
          ) : items.length === 0 ? (
            <Card padding={4}>
              <EmptyState
                title={t('sim.emptyTitle')}
                text={t('sim.emptyText')}
                action={<Button label={t('sim.create')} variant="primary" icon={<Plus size={16} />} onClick={() => setCreating(true)} />}
              />
            </Card>
          ) : (
            <SelectableCardGroup
              label={t('sim.title')}
              isLabelHidden
              orientation="vertical"
              value={selected ? String(selected) : null}
              onChange={v => setSelected(v ? Number(v) : null)}
            >
              {items.map(d => (
                <SelectableCard key={d.id} value={String(d.id)} label={d.label} padding={4} width="100%">
                  <VStack gap={2}>
                    <HStack gap={2} justify="between" vAlign="center" wrap="wrap">
                      <HStack gap={2} vAlign="center">
                        <Text color="accent" weight="bold">{d.led.on ? '●' : '○'}</Text>
                        <Text weight="semibold">{d.label}</Text>
                      </HStack>
                      <Text type="supporting" color="secondary">{t(`sim.phase.${d.phase}`) || d.phase}</Text>
                    </HStack>
                    <Text type="code" color="secondary">{d.mac}</Text>
                    {d.activation_code && (
                      <Text type="supporting">{t('sim.code')}: {d.activation_code}</Text>
                    )}
                    <HStack gap={3} wrap="wrap">
                      <Text type="supporting" color="secondary">{t('sim.volume')} <Text weight="semibold">{d.volume}</Text></Text>
                      <Text type="supporting" color="secondary">{t('sim.framesIn')} <Text weight="semibold">{d.framesIn}</Text></Text>
                      <Text type="supporting" color="secondary">{t('sim.framesOut')} <Text weight="semibold">{d.framesOut}</Text></Text>
                      <Text type="supporting" color="secondary">{t('sim.toolsCalled')} <Text weight="semibold">{d.toolsCalled}</Text></Text>
                      <Text type="supporting" color="secondary">{t('sim.pushes')} <Text weight="semibold">{d.pushes}</Text></Text>
                    </HStack>
                    {d.display && <Text type="supporting">{d.display}</Text>}
                  </VStack>
                </SelectableCard>
              ))}
            </SelectableCardGroup>
          )}
        </VStack>

        <Card padding={5}>
          <VStack gap={4}>
            <HStack gap={3} justify="between" vAlign="start">
              <VStack gap={1}>
                <Text weight="semibold" size="lg">{t('sim.telemetry')}</Text>
                {active && <Text type="supporting" color="secondary">{active.label} · {active.mac}</Text>}
              </VStack>
              {active && (
                <Button label={t('sim.clear')} variant="ghost" size="sm" isIconOnly icon={<X size={14} />} onClick={() => setEvents([])} />
              )}
            </HStack>

            {!active ? (
              <Text type="body" color="secondary">{t('sim.telemetryEmpty')}</Text>
            ) : (
              <>
                <VStack ref={logRef} gap={1} isScrollable height={320} padding={3} width="100%">
                  {events.length === 0 ? (
                    <Text type="supporting" color="secondary">—</Text>
                  ) : events.map((ev, i) => (
                    <HStack key={i} gap={2} wrap="nowrap">
                      <Text type="code" color="secondary">{new Date(ev.ts).toLocaleTimeString()}</Text>
                      <Text type="code" weight="semibold">{ev.kind}</Text>
                      <Text type="code">{ev.message}</Text>
                    </HStack>
                  ))}
                </VStack>

                <VStack gap={3}>
                  <HStack gap={2} width="100%" wrap="nowrap">
                    <TextInput
                      label={t('sim.say')}
                      isLabelHidden
                      placeholder={t('sim.sayPlaceholder')}
                      value={sayText}
                      onChange={setSayText}
                      onEnter={() => { if (sayText.trim()) command('say', sayText.trim()) }}
                      width="100%"
                    />
                    <Button
                      label={t('sim.say')}
                      variant="primary"
                      size="sm"
                      icon={<PaperPlaneTilt size={15} />}
                      isDisabled={!sayText.trim()}
                      onClick={() => command('say', sayText.trim())}
                    />
                  </HStack>
                  <HStack gap={2} wrap="wrap">
                    <Button label={t('sim.wake')} size="sm" icon={<Microphone size={14} />} onClick={() => command('wake')} />
                    <Button label={t('sim.abort')} size="sm" icon={<Stop size={14} />} onClick={() => command('abort')} />
                    <Button label={t('sim.reboot')} size="sm" icon={<ArrowsClockwise size={14} />} onClick={() => command('reboot')} />
                    <Button label={t('sim.remove')} variant="ghost" size="sm" icon={<Trash size={14} />} onClick={remove} />
                  </HStack>
                </VStack>
              </>
            )}
          </VStack>
        </Card>
      </Grid>

      {creating && (
        <Panel title={t('sim.createTitle')} description={t('sim.createDesc')} onClose={() => setCreating(false)}>
          <VStack gap={4}>
            <TextInput
              label={t('sim.label')}
              placeholder={t('sim.labelPlaceholder')}
              value={form.label}
              onChange={v => setForm({ ...form, label: v })}
            />
            <TextInput
              label={t('sim.board')}
              value={form.board}
              onChange={v => setForm({ ...form, board: v })}
            />
            <TextInput
              label={t('sim.version')}
              value={form.firmware}
              onChange={v => setForm({ ...form, firmware: v })}
            />
            {error && <Text type="supporting" color="secondary">{error}</Text>}
            <HStack gap={2}>
              <Button label={t('sim.create')} variant="primary" onClick={create} />
              <Button label={t('common.cancel')} variant="secondary" onClick={() => setCreating(false)} />
            </HStack>
          </VStack>
        </Panel>
      )}
    </VStack>
  )
}
