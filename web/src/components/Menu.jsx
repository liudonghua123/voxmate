import React, { useState } from 'react'
import { Check } from '@phosphor-icons/react'
import { Button } from '@astryxdesign/core/Button'
import { VStack } from '@astryxdesign/core/Layout'
import { Popover } from '@astryxdesign/core/Popover'

/** Anchored switcher menu built on Astryx Popover. */
export default function Menu({ trigger, items, label, title, align = 'end' }) {
  const [open, setOpen] = useState(false)
  return (
    <Popover
      label={label}
      padding={2}
      width={180}
      alignment={align}
      isOpen={open}
      onOpenChange={setOpen}
      content={
        <VStack gap={0.5}>
          {items.map(it => (
            <Button
              key={it.value}
              label={it.label}
              variant={it.checked ? 'secondary' : 'ghost'}
              size="sm"
              icon={it.icon}
              width="100%"
              endContent={it.checked ? <Check size={14} weight="bold" /> : null}
              onClick={() => { it.onSelect(); setOpen(false) }}
            />
          ))}
        </VStack>
      }
    >
      <Button
        label={label}
        tooltip={title || label}
        variant="ghost"
        size="sm"
        isIconOnly
        icon={trigger}
      />
    </Popover>
  )
}
