import React, { useState } from 'react'
import { useLocation, useNavigate } from 'react-router-dom'
import { AppShell } from '@astryxdesign/core/AppShell'
import { TopNav } from '@astryxdesign/core/TopNav'
import { SideNav, SideNavCollapseButton, SideNavItem } from '@astryxdesign/core/SideNav'
import { Button } from '@astryxdesign/core/Button'
import { HStack, VStack } from '@astryxdesign/core/Layout'
import { Text } from '@astryxdesign/core/Text'
import { Icon } from '@astryxdesign/core/Icon'
import {
  Broadcast, Cpu, DeviceMobile, DownloadSimple, Gauge, PlugsConnected, Robot, Wrench,
} from '@phosphor-icons/react'
import { useI18n } from '../i18n/index.jsx'
import SettingsBar from './SettingsBar.jsx'

const LINKS = [
  { to: '/', key: 'nav.dashboard', icon: <Gauge size={18} /> },
  { to: '/devices', key: 'nav.devices', icon: <DeviceMobile size={18} /> },
  { to: '/agents', key: 'nav.agents', icon: <Robot size={18} /> },
  { to: '/tools', key: 'nav.tools', icon: <Wrench size={18} /> },
  { to: '/push', key: 'nav.push', icon: <Broadcast size={18} /> },
  { to: '/firmware', key: 'nav.firmware', icon: <DownloadSimple size={18} /> },
  { to: '/simulator', key: 'nav.simulator', icon: <Cpu size={18} /> },
]

export default function Shell({ children, tenant, user, onLogout }) {
  const location = useLocation()
  const navigate = useNavigate()
  const { t } = useI18n()
  /* Keep the rail expanded by default: labels are the primary wayfinding.
     Collapsing is still available, but the tenant footer is hidden in rail
     mode so its text can never overflow the narrow column. */
  const [navCollapsed, setNavCollapsed] = useState(false)
  const collapsible = {
    isCollapsed: navCollapsed,
    onCollapsedChange: setNavCollapsed,
    hasButton: false,
  }

  const go = (to, e) => {
    if (e && (e.metaKey || e.ctrlKey || e.shiftKey || e.altKey || e.button !== 0)) return
    if (e) e.preventDefault()
    navigate(to)
  }

  const sideNav = (
    <SideNav
      collapsible={collapsible}
      header={
        <HStack gap={2} vAlign="center" padding={3} wrap="nowrap">
          {!navCollapsed && <Text type="supporting" color="secondary">{t('shell.workspace')}</Text>}
          <SideNavCollapseButton collapsible={collapsible} label={t('shell.toggleNav')} />
        </HStack>
      }
      footer={
        tenant && !navCollapsed ? (
          <VStack gap={1} padding={3}>
            <Text type="supporting" color="secondary" maxLines={1}>{t('shell.tenant', { slug: tenant.slug })}</Text>
            <Text weight="semibold" maxLines={1}>{tenant.name}</Text>
          </VStack>
        ) : null
      }
    >
      {LINKS.map(l => (
        <SideNavItem
          key={l.to}
          label={t(l.key)}
          icon={l.icon}
          href={l.to}
          isSelected={location.pathname === l.to}
          onClick={e => go(l.to, e)}
        />
      ))}
    </SideNav>
  )

  const topNav = (
    <TopNav
      label={t('shell.mainNav')}
      heading={
        <HStack gap={2} vAlign="center">
          <Icon icon={PlugsConnected} />
          <Text weight="bold" size="lg">VoxMate</Text>
        </HStack>
      }
      endContent={
        <HStack gap={2} vAlign="center" wrap="nowrap">
          <SettingsBar />
          <Button label={initials(user?.email)} tooltip={user?.email} variant="ghost" size="sm" isIconOnly />
          <Button label={t('shell.logout')} variant="ghost" size="sm" onClick={onLogout} />
        </HStack>
      }
    />
  )

  return (
    <AppShell topNav={topNav} sideNav={sideNav} contentPadding={6} height="fill">
      <VStack gap={6} maxWidth={1440} width="100%">
        {children}
        <HStack gap={4} justify="between" wrap="wrap" paddingBlockEnd={4}>
          <Text type="supporting" color="secondary">{t('shell.footerServer')}</Text>
          <HStack gap={4} wrap="wrap">
            <Text type="supporting" color="secondary">{t('shell.footerProtocol')}</Text>
            <Text type="supporting" color="secondary">{t('shell.footerLicense')}</Text>
          </HStack>
        </HStack>
      </VStack>
    </AppShell>
  )
}

function initials(email = '') {
  const name = email.split('@')[0] || 'U'
  return name.slice(0, 2).toUpperCase()
}
