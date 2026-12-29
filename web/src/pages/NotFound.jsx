import React from 'react'
import { useNavigate } from 'react-router-dom'
import { Compass } from '@phosphor-icons/react'
import { Button } from '@astryxdesign/core/Button'
import { EmptyState } from '../components/ui.jsx'
import { useI18n } from '../i18n/index.jsx'

export default function NotFound() {
  const { t } = useI18n()
  const nav = useNavigate()
  return (
    <EmptyState
      icon={<Compass size={24} />}
      title={t('nf.title')}
      text={t('nf.text')}
      action={<Button label={t('nf.back')} variant="primary" onClick={() => nav('/')} />}
    />
  )
}
