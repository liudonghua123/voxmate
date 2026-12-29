import React, { useMemo } from 'react'
import { MultiSelector } from '@astryxdesign/core/MultiSelector'
import { useI18n } from '../i18n/index.jsx'

/* Searchable multi-select for push targets.
   value = [] means broadcast to all devices; otherwise an array of device IDs. */
export default function DevicePicker({ devices = [], value = [], onChange }) {
  const { t } = useI18n()

  const options = useMemo(() => devices.map(d => ({
    value: String(d.id),
    label: `${d.name}${d.mac ? ` · ${d.mac}` : ''}`,
  })), [devices])

  const selected = value.map(String)

  function handleChange(next) {
    onChange(next.map(Number).filter(id => devices.some(d => d.id === id)))
  }

  return (
    <MultiSelector
      label={t('ps.targetTitle')}
      isLabelHidden
      description={t('ps.targetHelp')}
      options={options}
      value={selected}
      onChange={handleChange}
      hasSearch
      hasClear
      searchPlaceholder={t('ps.searchPlaceholder')}
      emptySearchText={t('ps.noMatch')}
      triggerDisplay="badges"
      maxBadges={3}
      width="100%"
      placeholder={t('ps.allDevices')}
    />
  )
}
