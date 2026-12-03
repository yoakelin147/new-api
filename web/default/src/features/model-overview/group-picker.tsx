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
import { useRef, useState } from 'react'
import { ChevronDown, ChevronLeft, ChevronRight } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { useDebounce } from '@/hooks/use-debounce'
import { Button } from '@/components/ui/button'
import {
  Command,
  CommandInput,
  CommandItem,
  CommandList,
} from '@/components/ui/command'
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from '@/components/ui/popover'
import { useOverviewPage, type GroupCatalog } from './api'

export function OverviewGroupPicker(props: {
  value: string
  onChange: (group: string) => void
}) {
  const { t } = useTranslation()
  const [open, setOpen] = useState(false)
  const [search, setSearch] = useState('')
  const [page, setPage] = useState(1)
  const input = useRef<HTMLInputElement>(null)
  const keyword = useDebounce(search.trim(), 400)
  const typing = keyword !== search.trim()
  const query = useOverviewPage<GroupCatalog>(
    'groups',
    { p: page, page_size: 8, q: keyword },
    open && !typing
  )
  const result = query.data?.page
  const busy = typing || query.isPending || query.isPlaceholderData
  const last = Math.max(1, Math.ceil((result?.total ?? 0) / 8))

  function select(group: string) {
    props.onChange(group)
    setOpen(false)
  }

  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger
        render={
          <Button variant='outline' size='sm' className='max-w-48 gap-2' />
        }
        aria-label={`${t('Filter by group')}: ${props.value || t('All groups')}`}
      >
        <span className='truncate'>{props.value || t('All groups')}</span>
        <ChevronDown aria-hidden='true' className='shrink-0 opacity-60' />
      </PopoverTrigger>
      {open && (
        <PopoverContent
          align='start'
          initialFocus={input}
          className='w-72 max-w-[calc(100vw-1.5rem)] gap-0 p-0'
          aria-label={t('Filter by group')}
        >
          <Command shouldFilter={false}>
            <CommandInput
              ref={input}
              value={search}
              placeholder={t('Search groups...')}
              aria-label={t('Search groups...')}
              onValueChange={(value) => {
                setSearch(value)
                setPage(1)
              }}
            />
            <CommandList>
              <CommandItem
                value='all'
                data-checked={!props.value}
                onSelect={() => select('')}
              >
                {t('All groups')}
              </CommandItem>
              {!busy &&
                !query.isError &&
                result?.items.map((group) => (
                  <CommandItem
                    key={group.name}
                    value={`group:${group.name}`}
                    data-checked={group.name === props.value}
                    onSelect={() => select(group.name)}
                  >
                    <div className='min-w-0'>
                      <div className='font-medium [overflow-wrap:anywhere]'>
                        {group.name}
                      </div>
                      {group.description && (
                        <div className='text-muted-foreground truncate text-xs'>
                          {group.description}
                        </div>
                      )}
                    </div>
                  </CommandItem>
                ))}
            </CommandList>
          </Command>
          <div className='text-muted-foreground flex min-h-9 items-center justify-between gap-2 border-t px-2 py-1 text-xs'>
            {busy ? (
              <span role='status'>{t('Loading...')}</span>
            ) : query.isError ? (
              <Button
                variant='ghost'
                size='sm'
                onClick={() => void query.refetch()}
              >
                {t('Retry')}
              </Button>
            ) : !result?.total ? (
              <span>{t('No group found.')}</span>
            ) : (
              <>
                <span>
                  {t('Total:')} {result.total.toLocaleString()}
                </span>
                <div className='flex items-center gap-1'>
                  <Button
                    variant='ghost'
                    size='icon-sm'
                    aria-label={t('Go to previous page')}
                    disabled={page <= 1}
                    onClick={() => setPage(page - 1)}
                  >
                    <ChevronLeft aria-hidden='true' />
                  </Button>
                  <span className='tabular-nums'>
                    {page} / {last}
                  </span>
                  <Button
                    variant='ghost'
                    size='icon-sm'
                    aria-label={t('Go to next page')}
                    disabled={page >= last}
                    onClick={() => setPage(page + 1)}
                  >
                    <ChevronRight aria-hidden='true' />
                  </Button>
                </div>
              </>
            )}
          </div>
        </PopoverContent>
      )}
    </Popover>
  )
}
