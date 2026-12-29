import React from 'react'
import { X } from '@phosphor-icons/react'
import { Button } from '@astryxdesign/core/Button'
import { Drawer } from '@astryxdesign/core/Drawer'
import { HStack, VStack } from '@astryxdesign/core/Layout'
import { Heading, Text } from '@astryxdesign/core/Text'
import { useI18n } from '../i18n/index.jsx'

/** Slide-over panel built on Astryx Drawer, used for editing flows. */
export default function Panel({ title, description, onClose, children, footer, width = 460 }) {
  const { t } = useI18n()
  return (
    <Drawer
      isOpen
      onOpenChange={open => { if (!open) onClose() }}
      label={title}
      width={width}
      padding={5}
    >
      <VStack gap={4}>
        <HStack gap={3} justify="between" vAlign="start">
          <VStack gap={1}>
            <Heading level={3}>{title}</Heading>
            {description && <Text type="supporting" color="secondary">{description}</Text>}
          </VStack>
          <Button
            label={t('shell.close')}
            variant="ghost"
            size="sm"
            isIconOnly
            icon={<X size={16} />}
            onClick={onClose}
          />
        </HStack>
        <VStack gap={4}>{children}</VStack>
        {footer && <HStack gap={2} justify="end">{footer}</HStack>}
      </VStack>
    </Drawer>
  )
}
