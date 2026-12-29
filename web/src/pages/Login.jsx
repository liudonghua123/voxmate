import React, { useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { PlugsConnected } from '@phosphor-icons/react'
import { Banner } from '@astryxdesign/core/Banner'
import { Button } from '@astryxdesign/core/Button'
import { Card } from '@astryxdesign/core/Card'
import { Center } from '@astryxdesign/core/Center'
import { Icon } from '@astryxdesign/core/Icon'
import { HStack, VStack } from '@astryxdesign/core/Layout'
import { Heading, Text } from '@astryxdesign/core/Text'
import { TextInput } from '@astryxdesign/core/TextInput'
import { login } from '../api.js'
import { useI18n } from '../i18n/index.jsx'
import SettingsBar from '../components/SettingsBar.jsx'

export default function Login() {
  const [email, setEmail] = useState('ops@qingyou.dev')
  const [password, setPassword] = useState('admin123')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const nav = useNavigate()
  const { t } = useI18n()

  async function submit(e) {
    e.preventDefault()
    setError('')
    if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email)) {
      setError(t('login.invalidEmail'))
      return
    }
    if (password.length < 6) {
      setError(t('login.shortPassword'))
      return
    }
    setBusy(true)
    try {
      await login(email, password)
      nav('/')
    } catch {
      setError(t('login.badCredentials'))
    } finally {
      setBusy(false)
    }
  }

  return (
    <Center padding={6} minHeight="100dvh" role="main">
      <VStack gap={4} width="100%" maxWidth={420}>
        <HStack justify="end">
          <SettingsBar compact />
        </HStack>
        <VStack gap={2} hAlign="center">
          <Icon icon={PlugsConnected} size="lg" />
          <Heading level={1} accessibilityLevel={1}>{t('login.title')}</Heading>
          <Text type="body" color="secondary">{t('login.subtitle')}</Text>
        </VStack>

        <Card padding={8} width="100%">
          <VStack gap={4}>
            {error && <Banner status="error" title={error} container="card" collapsible={false} />}
            <form onSubmit={submit} noValidate>
              <VStack gap={4}>
                <TextInput
                  label={t('login.email')}
                  type="email"
                  value={email}
                  onChange={setEmail}
                  placeholder="ops@qingyou.dev"
                  autoComplete="username"
                />
                <TextInput
                  label={t('login.password')}
                  type="password"
                  value={password}
                  onChange={setPassword}
                  autoComplete="current-password"
                />
                <Button
                  label={busy ? t('login.busy') : t('login.submit')}
                  type="submit"
                  variant="primary"
                  size="lg"
                  width="100%"
                  isLoading={busy}
                />
              </VStack>
            </form>
            <Text type="supporting" color="secondary">{t('login.demo')}</Text>
          </VStack>
        </Card>
      </VStack>
    </Center>
  )
}
