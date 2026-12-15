import { useState, type ReactNode } from 'react'
import { ChevronLeft, ChevronRight, Search } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'

export function GroupPager({
  page,
  total,
  onChange,
  busy,
}: {
  page: number
  total: number
  onChange: (page: number) => void
  busy?: boolean
}) {
  const { t } = useTranslation()
  return (
    <div className='text-muted-foreground flex items-center justify-end gap-2 text-xs tabular-nums'>
      <span aria-live='polite'>
        {t('Page {{current}} of {{total}}', { current: page, total })}
      </span>
      <Button
        type='button'
        size='icon-sm'
        variant='outline'
        disabled={busy || page <= 1}
        aria-label={t('Previous')}
        onClick={() => onChange(page - 1)}
      >
        <ChevronLeft aria-hidden='true' />
      </Button>
      <Button
        type='button'
        size='icon-sm'
        variant='outline'
        disabled={busy || page >= total}
        aria-label={t('Next')}
        onClick={() => onChange(page + 1)}
      >
        <ChevronRight aria-hidden='true' />
      </Button>
    </div>
  )
}

export function PaginatedGroups<T>({
  groups,
  keywords,
  children,
  pageSize = 8,
}: {
  groups: readonly T[]
  keywords: (group: T) => string
  children: (groups: readonly T[]) => ReactNode
  pageSize?: number
}) {
  const { t } = useTranslation()
  const [search, setSearch] = useState('')
  const [page, setPage] = useState(1)
  const term = search.trim().toLowerCase()
  const filtered = term
    ? groups.filter((group) => keywords(group).toLowerCase().includes(term))
    : groups
  const total = Math.max(1, Math.ceil(filtered.length / pageSize))
  const current = Math.min(page, total)
  return (
    <div className='grid min-w-0 gap-3'>
      {(groups.length > pageSize || search !== '') && (
        <div className='relative w-full sm:max-w-xs'>
          <Search
            className='text-muted-foreground pointer-events-none absolute start-2.5 top-2 size-4'
            aria-hidden='true'
          />
          <Input
            className='ps-8'
            value={search}
            placeholder={t('Search groups')}
            aria-label={t('Search groups')}
            onChange={(event) => {
              setSearch(event.target.value)
              setPage(1)
            }}
          />
        </div>
      )}
      {filtered.length ? (
        children(filtered.slice((current - 1) * pageSize, current * pageSize))
      ) : (
        <p className='text-muted-foreground bg-muted/25 rounded-lg px-4 py-5 text-center text-sm'>
          {t(term ? 'No matching groups' : 'No results found.')}
        </p>
      )}
      {total > 1 && (
        <GroupPager page={current} total={total} onChange={setPage} />
      )}
    </div>
  )
}
