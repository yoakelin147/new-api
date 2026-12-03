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
import { useState, type FormEvent } from 'react'
import { ChevronLeft, ChevronRight } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import type { ResultsPage } from './api'

export const overviewSelectClass =
  'bg-background focus-visible:ring-ring h-8 rounded-md border px-2 text-sm focus-visible:ring-2 focus-visible:outline-none'

export function OverviewPagination({
  result,
  updating,
  sizes = [5, 10, 20, 50, 100],
  itemLabel,
  onPage,
  onPageSize,
}: {
  result: ResultsPage<unknown>
  updating: boolean
  sizes?: number[]
  itemLabel?: string
  onPage: (page: number) => void
  onPageSize: (size: number) => void
}) {
  const { t, i18n } = useTranslation()
  const last = Math.max(1, Math.ceil(result.total / result.page_size))
  const at = Math.min(result.page, last)
  const [editing, setEditing] = useState<{ base: number; value: string }>()
  const start = result.items.length
    ? (result.page - 1) * result.page_size + 1
    : 0
  const end = start ? start + result.items.length - 1 : 0
  const number = new Intl.NumberFormat(i18n.language)
  const typed = editing?.base === at ? editing.value : String(at)

  function jump(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const target = Number(typed)
    if (
      !updating &&
      Number.isSafeInteger(target) &&
      target >= 1 &&
      target <= last &&
      target !== result.page
    )
      onPage(target)
    setEditing(undefined)
  }
  return (
    <nav
      aria-label={t('Pagination')}
      className='text-muted-foreground flex flex-wrap items-center justify-between gap-2 border-t px-3 py-2.5 text-xs sm:px-4 sm:text-sm'
    >
      <span className='tabular-nums' role='status'>
        {itemLabel
          ? t('Showing {{start}}–{{end}} of {{total}} · {{items}}', {
              start: number.format(start),
              end: number.format(end),
              total: number.format(result.total),
              items: itemLabel,
            })
          : `${t('Total:')} ${number.format(result.total)}`}
      </span>
      <div className='flex items-center gap-2'>
        <label className='flex items-center gap-1.5'>
          <span className='hidden sm:inline'>{t('Rows per page')}</span>
          <select
            aria-label={t('Rows per page')}
            className={overviewSelectClass}
            value={result.page_size}
            onChange={(event) => onPageSize(Number(event.target.value))}
          >
            {sizes.map((size) => (
              <option key={size} value={size}>
                {size}
              </option>
            ))}
          </select>
        </label>
        <Button
          size='icon-sm'
          variant='outline'
          className='aria-disabled:opacity-50'
          aria-label={t('Go to previous page')}
          aria-disabled={updating || result.page <= 1}
          onClick={() => {
            if (!updating && result.page > 1)
              onPage(Math.min(result.page - 1, last))
          }}
        >
          <ChevronLeft aria-hidden='true' />
        </Button>
        <form
          className='flex items-center gap-1 whitespace-nowrap tabular-nums'
          onSubmit={jump}
        >
          <Input
            type='text'
            inputMode='numeric'
            enterKeyHint='go'
            pattern='[0-9]+'
            maxLength={7}
            aria-label={t('Jump to page')}
            className='h-7 w-11 px-1 text-center text-xs sm:w-14'
            disabled={updating || last <= 1}
            value={typed}
            onChange={(event) =>
              setEditing({ base: at, value: event.target.value })
            }
            onBlur={() => setEditing(undefined)}
          />
          <span className='text-foreground'>/ {number.format(last)}</span>
        </form>
        <Button
          size='icon-sm'
          variant='outline'
          className='aria-disabled:opacity-50'
          aria-label={t('Go to next page')}
          aria-disabled={updating || result.page >= last}
          onClick={() => {
            if (!updating && result.page < last) onPage(result.page + 1)
          }}
        >
          <ChevronRight aria-hidden='true' />
        </Button>
      </div>
    </nav>
  )
}
