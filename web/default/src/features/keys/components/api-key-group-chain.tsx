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
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  ApiKeyGroupCombobox,
  type ApiKeyGroupOption,
} from './api-key-group-combobox'

type Props = {
  options: ApiKeyGroupOption[]
  value: string[]
  onChange: (groups: string[]) => void
  disabled?: boolean
}

export function ApiKeyGroupChain({
  options,
  value,
  onChange,
  disabled,
}: Props) {
  const { t } = useTranslation()
  const [dragged, setDragged] = useState<number | null>(null)
  const move = (from: number, to: number) => {
    if (disabled || to < 0 || to >= value.length || from === to) return
    const groups = [...value]
    const [group] = groups.splice(from, 1)
    groups.splice(to, 0, group)
    onChange(groups)
  }
  return (
    <div className='flex min-w-0 flex-col gap-3'>
      <p className='text-muted-foreground text-xs'>
        {t(
          'Try groups from top to bottom. Fall back when the current group is unavailable.'
        )}
      </p>
      <ApiKeyGroupCombobox
        options={options.filter((option) => !value.includes(option.value))}
        onValueChange={(group) => onChange([...value, group])}
        placeholder={t('Selected {{count}}/20 groups · Add group', {
          count: value.length,
        })}
        disabled={disabled || value.length >= 20}
      />
      <ol
        className='flex flex-col gap-2'
        aria-label={t('Group priority order')}
      >
        {value.map((group, index) => {
          const option = options.find((option) => option.value === group)
          return (
            <li
              key={group}
              className='flex min-w-0 items-center gap-2 rounded-lg border p-3'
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
              <div className='flex min-w-0 flex-1 flex-col gap-1'>
                <span className='truncate text-sm font-medium' title={group}>
                  {group}
                </span>
                {option?.desc && (
                  <span className='text-muted-foreground line-clamp-2 text-xs'>
                    {option.desc}
                  </span>
                )}
                {!option && (
                  <span className='text-destructive text-xs'>
                    {t('Group is no longer available')}
                  </span>
                )}
              </div>
              {option?.ratio !== undefined && (
                <Badge variant='outline'>{option.ratio}x</Badge>
              )}
              <div className='flex shrink-0 items-center'>
                <Button
                  type='button'
                  variant='ghost'
                  size='icon-sm'
                  disabled={disabled || index === 0}
                  aria-label={t('Move {{group}} up', { group })}
                  onClick={() => move(index, index - 1)}
                >
                  <ArrowUp />
                </Button>
                <Button
                  type='button'
                  variant='ghost'
                  size='icon-sm'
                  disabled={disabled || index === value.length - 1}
                  aria-label={t('Move {{group}} down', { group })}
                  onClick={() => move(index, index + 1)}
                >
                  <ArrowDown />
                </Button>
                <Button
                  type='button'
                  variant='ghost'
                  size='icon-sm'
                  disabled={disabled}
                  aria-label={t('Remove {{group}}', { group })}
                  onClick={() =>
                    onChange(value.filter((item) => item !== group))
                  }
                >
                  <X />
                </Button>
              </div>
            </li>
          )
        })}
      </ol>
    </div>
  )
}
