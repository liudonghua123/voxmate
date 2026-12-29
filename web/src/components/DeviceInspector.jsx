import React, { useEffect, useState } from 'react'
import { HStack, VStack } from '@astryxdesign/core/Layout'
import { Text } from '@astryxdesign/core/Text'
import { api } from '../api.js'
import { useI18n } from '../i18n/index.jsx'
import Panel from './Panel.jsx'
import { CopyRow, Tag } from './ui.jsx'

const mb = n => (n ? (n / 1024 / 1024).toFixed(n % (1024 * 1024) ? 1 : 0) + ' MB' : '')
const hex = n => '0x' + Number(n || 0).toString(16).toUpperCase()
const dash = '—'

function parseJSON(raw, fallback) {
  try {
    const v = JSON.parse(raw)
    return v ?? fallback
  } catch {
    return fallback
  }
}

function Section({ title, note, children }) {
  return (
    <VStack gap={2}>
      <HStack gap={2} justify="between" vAlign="baseline" wrap="wrap">
        <Text weight="semibold">{title}</Text>
        {note && <Text type="supporting" color="secondary">{note}</Text>}
      </HStack>
      <VStack gap={2}>{children}</VStack>
    </VStack>
  )
}

function Field({ label, value, code }) {
  return (
    <HStack gap={3} justify="between" vAlign="start" wrap="nowrap">
      <Text type="supporting" color="secondary">{label}</Text>
      <VStack gap={0} hAlign="end" maxWidth={320}>
        <Text type={code ? 'code' : 'body'} maxLines={2} wordBreak="break-all">
          {value || dash}
        </Text>
      </VStack>
    </HStack>
  )
}

/** Read-only diagnostics drawer for one device: upstream v2 identity,
 *  capability bits, partition layout and the next OTA decision. */
export default function DeviceInspector({ device, onClose }) {
  const { t, dateLocale } = useI18n()
  const [preview, setPreview] = useState(undefined) // undefined = loading, null = failed

  useEffect(() => {
    let alive = true
    setPreview(undefined)
    api(`/devices/${device.id}/ota-preview`)
      .then(p => { if (alive) setPreview(p) })
      .catch(() => { if (alive) setPreview(null) })
    return () => { alive = false }
  }, [device.id])

  const features = parseJSON(device.features, {})
  const featureEntries = Object.entries(features)
  const partitions = parseJSON(device.partition_table, [])
  const otaSlots = Array.isArray(partitions)
    ? partitions.filter(p => p && (p.subtype === 16 || p.subtype === 17))
    : []
  const fw = preview?.firmware || {}

  return (
    <Panel
      title={t('dev.inspectTitle')}
      description={`${device.name} · ${device.mac}`}
      width={560}
      onClose={onClose}
    >
      <Section title={t('dev.inspectIdentity')} note={device.online ? t('common.online') : t('common.offline')}>
        <Field label={t('dev.f.mac')} value={device.mac} code />
        <Field label={t('dev.f.clientId')} value={device.client_id} code />
        <Field label={t('dev.f.boardType')} value={device.board} code />
        <Field label={t('dev.f.boardName')} value={device.board_name} />
        <Field label={t('dev.f.manufacturer')} value={device.manufacturer} />
        <Field label={t('dev.f.chip')} value={device.chip_model} code />
        <Field label={t('dev.f.flash')} value={mb(device.flash_size)} />
        <Field label={t('dev.f.firmware')} value={device.firmware} code />
        <Field label={t('dev.f.idf')} value={device.idf_version} code />
        <Field label={t('dev.f.language')} value={device.language} />
        <Field label={t('dev.f.userAgent')} value={device.user_agent} code />
        <Field label={t('dev.f.serial')} value={device.serial_number} code />
        <Field label={t('dev.f.activationVer')} value={device.activation_version ? `v${device.activation_version}` : ''} />
        <Field label={t('dev.f.activated')} value={device.activated ? t('common.yes') : t('common.no')} />
        <Field label={t('dev.f.lastSeen')} value={device.last_seen_at ? new Date(device.last_seen_at).toLocaleString(dateLocale) : ''} />
        {device.elf_sha256 && (
          <VStack gap={1}>
            <Text type="supporting" color="secondary">{t('dev.f.elf')}</Text>
            <CopyRow value={device.elf_sha256} />
          </VStack>
        )}
        {device.activation_proof && (
          <VStack gap={1}>
            <Text type="supporting" color="secondary">{t('dev.f.proof')}</Text>
            <CopyRow value={device.activation_proof} />
          </VStack>
        )}
      </Section>

      <Section title={t('dev.inspectOta')} note={preview === undefined ? t('dev.loadingPreview') : ''}>
        {preview === null ? (
          <Text type="supporting" color="secondary">{t('dev.previewFailed')}</Text>
        ) : preview === undefined ? (
          <Text type="supporting" color="secondary">{t('dev.loadingPreview')}</Text>
        ) : (
          <>
            <HStack gap={2} vAlign="center" wrap="wrap">
              <Tag tone={preview.will_upgrade ? 'warn' : 'idle'}>
                {preview.will_upgrade ? t('dev.ota.willUpgrade') : t('dev.ota.noUpgrade')}
              </Tag>
              {fw.force ? <Tag tone="warn">{t('dev.ota.force')}</Tag> : null}
            </HStack>
            <Field label={t('dev.ota.target')} value={fw.version || preview.current_version} code />
            <Field label={t('dev.ota.inactiveSlot')} value={mb(preview.inactive_partition_size) || t('dev.ota.unknown')} />
            <Field label={t('dev.ota.compatible')} value={`${preview.compatible_count} / ${preview.total_count}`} />
            {fw.url && (
              <VStack gap={1}>
                <Text type="supporting" color="secondary">{t('dev.ota.url')}</Text>
                <CopyRow value={fw.url} />
              </VStack>
            )}
          </>
        )}
      </Section>

      <Section title={t('dev.inspectFeatures')} note={featureEntries.length ? t('dev.featureCount', { n: featureEntries.length }) : ''}>
        {featureEntries.length === 0 ? (
          <Text type="supporting" color="secondary">{t('dev.none')}</Text>
        ) : (
          <HStack gap={2} wrap="wrap">
            {featureEntries.map(([k, v]) => (
              <Tag key={k} tone={v ? 'live' : 'idle'}>{v ? k : `${k}: false`}</Tag>
            ))}
          </HStack>
        )}
      </Section>

      <Section title={t('dev.inspectPartitions')} note={device.ota_label ? `${t('dev.part.current')} ${device.ota_label}` : ''}>
        {otaSlots.length === 0 ? (
          <Text type="supporting" color="secondary">{t('dev.none')}</Text>
        ) : (
          <VStack gap={2}>
            {otaSlots.map((p, i) => (
              <HStack key={`${p.label}-${i}`} gap={2} justify="between" vAlign="center" wrap="wrap">
                <HStack gap={2} vAlign="center">
                  <Text type="code">{p.label}</Text>
                  {p.label === device.ota_label && <Tag tone="live">{t('dev.part.current')}</Tag>}
                </HStack>
                <Text type="supporting" color="secondary">
                  {hex(p.address)} · {mb(p.size)}
                </Text>
              </HStack>
            ))}
          </VStack>
        )}
      </Section>
    </Panel>
  )
}
