import React from 'react'
import { Check, Copy } from '@phosphor-icons/react'
import { Badge } from '@astryxdesign/core/Badge'
import { Banner } from '@astryxdesign/core/Banner'
import { Button } from '@astryxdesign/core/Button'
import { Card } from '@astryxdesign/core/Card'
import { Center } from '@astryxdesign/core/Center'
import { HStack, VStack } from '@astryxdesign/core/Layout'
import { SegmentedControl, SegmentedControlItem } from '@astryxdesign/core/SegmentedControl'
import { Skeleton as AstryxSkeleton } from '@astryxdesign/core/Skeleton'
import { StatusDot } from '@astryxdesign/core/StatusDot'
import { Text, Heading } from '@astryxdesign/core/Text'
import { useI18n } from '../i18n/index.jsx'

export function PageHead({ title, subtitle, action, note }) {
  return (
    <HStack gap={4} justify="between" vAlign="end" wrap="wrap">
      <VStack gap={1} maxWidth={720}>
        <Heading level={1}>{title}</Heading>
        {subtitle && <Text type="body" color="secondary">{subtitle}</Text>}
      </VStack>
      {action || (note && <Text type="supporting" color="secondary">{note}</Text>)}
    </HStack>
  )
}

const TONE = {
  live: 'success',
  idle: 'neutral',
  warn: 'warning',
  bad: 'error',
}

export function LiveBadge({ online }) {
  const { t } = useI18n()
  return (
    <HStack gap={1} vAlign="center">
      <StatusDot variant={online ? 'success' : 'neutral'} label={online ? t('common.online') : t('common.offline')} isPulsing={online} />
      <Text type="supporting" color={online ? 'primary' : 'secondary'}>
        {online ? t('common.online') : t('common.offline')}
      </Text>
    </HStack>
  )
}

export function Tag({ tone = 'idle', children }) {
  return <Badge variant={TONE[tone] || 'neutral'} label={String(children)} />
}

export function Stat({ label, value, unit, icon }) {
  return (
    <Card padding={4}>
      <VStack gap={2}>
        <HStack gap={1} vAlign="center">
          <Text type="supporting" color="secondary">{icon}</Text>
          <Text type="supporting" color="secondary">{label}</Text>
        </HStack>
        <HStack gap={1} vAlign="baseline" wrap="nowrap">
          <Text size="3xl" weight="semibold" hasTabularNumbers>{value}</Text>
          {unit && <Text type="supporting" color="secondary">{unit}</Text>}
        </HStack>
      </VStack>
    </Card>
  )
}

export function Skeleton({ h = 16, w = '100%', r = 3 }) {
  return <AstryxSkeleton width={w} height={h} radius={r >= 8 ? 'rounded' : 3} />
}

export function TableSkeleton({ rows = 5, cols = 4 }) {
  return (
    <VStack gap={3}>
      {Array.from({ length: rows }).map((_, i) => (
        <HStack key={i} gap={4}>
          {Array.from({ length: cols }).map((__, j) => (
            <AstryxSkeleton key={j} height={14} width={j === 0 ? '28%' : '16%'} />
          ))}
        </HStack>
      ))}
    </VStack>
  )
}

export function EmptyState({ icon, title, text, action }) {
  return (
    <Center padding={8}>
      <VStack gap={2} hAlign="center" maxWidth={420}>
        {icon && <Text color="secondary">{icon}</Text>}
        <Heading level={3}>{title}</Heading>
        <Text type="body" color="secondary">{text}</Text>
        {action}
      </VStack>
    </Center>
  )
}

export function FieldError({ children }) {
  if (!children) return null
  return <Banner status="error" title={children} container="card" collapsible={false} />
}

export function CopyRow({ value }) {
  const [done, setDone] = React.useState(false)
  const { t } = useI18n()
  async function copy() {
    try {
      await navigator.clipboard.writeText(value)
      setDone(true)
      setTimeout(() => setDone(false), 1600)
    } catch { /* clipboard unavailable */ }
  }
  return (
    <HStack gap={2} vAlign="center" width="100%" wrap="nowrap">
      <Card variant="muted" padding={3} width="100%">
        <Text type="code" maxLines={1} wordBreak="break-all">{value}</Text>
      </Card>
      <Button
        label={done ? t('common.copied') : t('common.copy')}
        tooltip={done ? t('common.copied') : t('common.copy')}
        size="sm"
        variant="secondary"
        isIconOnly
        icon={done ? <Check size={14} weight="bold" /> : <Copy size={14} />}
        onClick={copy}
      />
    </HStack>
  )
}

export function Notice({ tone = 'plain', children }) {
  const status = tone === 'bad' ? 'error' : tone === 'warn' ? 'warning' : 'info'
  return <Banner status={status} title={children} container="card" collapsible={false} />
}

export function Segmented({ value, onChange, options }) {
  const { t } = useI18n()
  return (
    <SegmentedControl value={value} onChange={onChange} label={t('ps.typeTitle')} layout="hug">
      {options.map(o => (
        <SegmentedControlItem key={o.value} value={o.value} label={o.label} />
      ))}
    </SegmentedControl>
  )
}
