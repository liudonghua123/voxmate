import React, { useEffect, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { Broadcast, DeviceMobile, Robot, TerminalWindow, Wrench } from '@phosphor-icons/react'
import { Button } from '@astryxdesign/core/Button'
import { Card } from '@astryxdesign/core/Card'
import { Grid } from '@astryxdesign/core/Grid'
import { VStack } from '@astryxdesign/core/Layout'
import { Text } from '@astryxdesign/core/Text'
import { api } from '../api.js'
import { useApp } from '../App.jsx'
import { useI18n } from '../i18n/index.jsx'
import { CopyRow, PageHead, Skeleton, Stat } from '../components/ui.jsx'

export default function Dashboard() {
  const { tenant } = useApp()
  const { t } = useI18n()
  const nav = useNavigate()
  const [stats, setStats] = useState(null)

  useEffect(() => {
    let alive = true
    const pull = () => api('/stats').then(s => alive && setStats(s)).catch(() => {})
    pull()
    const timer = setInterval(pull, 8000)
    return () => { alive = false; clearInterval(timer) }
  }, [])

  const origin = window.location.origin
  return (
    <VStack gap={6}>
      <PageHead
        title={t('dash.title')}
        subtitle={`${tenant ? t('dash.subTenant', { name: tenant.name, slug: tenant.slug }) : t('dash.subLoading')} · ${t('dash.subTail')}`}
        action={<Button label={t('dash.manageDevices')} variant="primary" icon={<DeviceMobile size={16} />} onClick={() => nav('/devices')} />}
      />

      <Grid columns={{ minWidth: 190, max: 5 }} gap={3}>
        {!stats ? (
          Array.from({ length: 5 }).map((_, i) => (
            <Card key={i} padding={4}>
              <VStack gap={2}>
                <Skeleton h={14} w="52%" />
                <Skeleton h={32} w="38%" />
              </VStack>
            </Card>
          ))
        ) : (
          <>
            <Stat label={t('dash.statDevices')} value={stats.devices} unit={t('dash.unitDevices')} icon={<DeviceMobile size={14} />} />
            <Stat label={t('dash.statOnline')} value={stats.online} unit={t('dash.unitOnline')} icon={<TerminalWindow size={14} />} />
            <Stat label={t('dash.statAgents')} value={stats.agents} unit={t('dash.unitAgents')} icon={<Robot size={14} />} />
            <Stat label={t('dash.statTools')} value={stats.tools} unit={t('dash.unitTools')} icon={<Wrench size={14} />} />
            <Stat label={t('dash.statPushes')} value={stats.pushes} unit={t('dash.unitPushes')} icon={<Broadcast size={14} />} />
          </>
        )}
      </Grid>

      <Grid columns={{ minWidth: 360, max: 2 }} gap={4}>
        <Card padding={5}>
          <VStack gap={4}>
            <VStack gap={1}>
              <Text weight="semibold" size="lg">{t('dash.connTitle')}</Text>
              <Text type="supporting" color="secondary">{t('dash.connNote')}</Text>
            </VStack>
            <VStack gap={3}>
              <VStack gap={1}>
                <Text type="supporting" color="secondary">{t('dash.otaLabel')}</Text>
                <CopyRow value={`POST ${origin}/xiaozhi/ota/`} />
              </VStack>
              <VStack gap={1}>
                <Text type="supporting" color="secondary">{t('dash.wsLabel')}</Text>
                <CopyRow value={`${origin.replace(/^http/, 'ws')}/xiaozhi/v1/`} />
              </VStack>
              <VStack gap={1}>
                <Text type="supporting" color="secondary">{t('dash.mcpLabel')}</Text>
                <CopyRow value={`POST ${origin}/mcp`} />
              </VStack>
            </VStack>
          </VStack>
        </Card>

        <Card padding={5}>
          <VStack gap={4}>
            <VStack gap={1}>
              <Text weight="semibold" size="lg">{t('dash.keyTitle')}</Text>
              <Text type="supporting" color="secondary">{t('dash.keyNote')}</Text>
            </VStack>
            {tenant ? (
              <VStack gap={3}>
                <CopyRow value={tenant.api_key} />
                <Text type="supporting" color="secondary">{t('dash.keyHint')}</Text>
              </VStack>
            ) : <Skeleton h={40} />}
          </VStack>
        </Card>
      </Grid>
    </VStack>
  )
}
