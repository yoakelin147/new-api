/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import { useState } from 'react'
import { ArrowDown, ArrowUp, GripVertical, X } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Button } from '@/components/ui/button'
import { Label } from '@/components/ui/label'
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import type { UserGroupRouting } from '../api'

export function UserChannelPriorityEditor({
  group,
  channels,
  value,
  onChange,
  disabled,
}: {
  group: string
  channels: UserGroupRouting['channels']
  value: number[]
  onChange: (value: number[]) => void
  disabled: boolean
}) {
  const { t } = useTranslation()
  const [dragged, setDragged] = useState<number | null>(null)
  const items = channels
    .filter((channel) => !value.includes(channel.id))
    .map((channel) => ({
      value: String(channel.id),
      label: `#${channel.id} ${channel.name}${channel.status !== 1 ? ` (${t('Disabled')})` : ''}`,
    }))
  const move = (from: number, to: number) => {
    if (disabled || to < 0 || to >= value.length || from === to) return
    const next = [...value]
    const [channel] = next.splice(from, 1)
    next.splice(to, 0, channel)
    onChange(next)
  }
  return (
    <div className='flex min-w-0 flex-col gap-2'>
      <Label htmlFor={`preferred-channel-${group}`}>{group}</Label>
      <Select
        items={items}
        value={null}
        disabled={disabled || items.length === 0}
        onValueChange={(id) => {
          if (id !== null) onChange([...value, Number(id)])
        }}
      >
        <SelectTrigger id={`preferred-channel-${group}`} className='w-full'>
          <SelectValue placeholder={t('Add preferred channel')} />
        </SelectTrigger>
        <SelectContent alignItemWithTrigger={false}>
          <SelectGroup>
            {items.map((item) => (
              <SelectItem key={item.value} value={item.value}>
                {item.label}
              </SelectItem>
            ))}
          </SelectGroup>
        </SelectContent>
      </Select>
      {value.length === 0 ? (
        <p className='text-muted-foreground text-xs'>
          {t('Use channel priority and weight')}
        </p>
      ) : (
        <ol
          className='flex flex-col gap-2'
          aria-label={t('Channel priority for {{group}}', { group })}
        >
          {value.map((id, index) => {
            const channel = channels.find((channel) => channel.id === id)
            const name = channel
              ? `#${id} ${channel.name}`
              : `#${id} (${t('Unavailable')})`
            return (
              <li
                key={id}
                className='flex min-w-0 items-center gap-2 rounded-lg border px-2 py-1.5'
                onDragOver={(event) => {
                  if (!disabled) event.preventDefault()
                }}
                onDrop={(event) => {
                  event.preventDefault()
                  if (dragged !== null) move(dragged, index)
                  setDragged(null)
                }}
              >
                <span
                  draggable={!disabled}
                  onDragStart={() => setDragged(index)}
                  onDragEnd={() => setDragged(null)}
                  className='text-muted-foreground cursor-grab'
                  aria-hidden='true'
                >
                  <GripVertical className='size-4' />
                </span>
                <span className='text-muted-foreground text-xs tabular-nums'>
                  {index + 1}
                </span>
                <span className='min-w-0 flex-1 truncate text-sm' title={name}>
                  {name}
                  {channel?.status !== 1 && channel
                    ? ` (${t('Disabled')})`
                    : ''}
                </span>
                <div className='flex shrink-0 items-center'>
                  <Button
                    type='button'
                    variant='ghost'
                    size='icon-sm'
                    disabled={disabled || index === 0}
                    aria-label={t('Move channel {{id}} up', { id })}
                    onClick={() => move(index, index - 1)}
                  >
                    <ArrowUp />
                  </Button>
                  <Button
                    type='button'
                    variant='ghost'
                    size='icon-sm'
                    disabled={disabled || index === value.length - 1}
                    aria-label={t('Move channel {{id}} down', { id })}
                    onClick={() => move(index, index + 1)}
                  >
                    <ArrowDown />
                  </Button>
                  <Button
                    type='button'
                    variant='ghost'
                    size='icon-sm'
                    disabled={disabled}
                    aria-label={t('Remove channel {{id}}', { id })}
                    onClick={() =>
                      onChange(value.filter((channelID) => channelID !== id))
                    }
                  >
                    <X />
                  </Button>
                </div>
              </li>
            )
          })}
        </ol>
      )}
    </div>
  )
}
