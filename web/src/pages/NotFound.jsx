import React from 'react'
import { Link } from 'react-router-dom'
import { Compass } from '@phosphor-icons/react'
import { useI18n } from '../i18n/index.jsx'

export default function NotFound() {
  const { t } = useI18n()
  return (
    <div className="empty-state" style={{ paddingTop: 96 }}>
      <div className="empty-icon"><Compass size={24} /></div>
      <div className="empty-title">{t('nf.title')}</div>
      <p className="empty-text">{t('nf.text')}</p>
      <Link className="btn btn-primary" to="/">{t('nf.back')}</Link>
    </div>
  )
}
