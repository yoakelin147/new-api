import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { Check, ChevronsUpDown } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { useAuthStore } from '@/stores/auth-store'
import { useDebounce } from '@/hooks/use-debounce'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import {
  Popover,
  PopoverContent,
  PopoverTitle,
  PopoverTrigger,
} from '@/components/ui/popover'
import { request } from './api'
import { GroupPager } from './group-pagination'
import { UsageNotice } from './usage-panels'

export type CustomerFilter = { id: string; username: string }

export function CustomerPicker(props: {
  value?: CustomerFilter
  onChange: (value?: CustomerFilter) => void
}) {
  const { t } = useTranslation()
  const userId = useAuthStore((state) => state.auth.user?.id)
  const [open, setOpen] = useState(false)
  const [page, setPage] = useState(1)
  const [search, setSearch] = useState('')
  const term = useDebounce(search.trim(), 350)
  const pending = term !== search.trim()
  const customers = useQuery({
    queryKey: ['reseller', userId, 'usage-customers', term, page],
    queryFn: ({ signal }) => {
      const params = new URLSearchParams({
        p: String(page),
        page_size: '8',
        q: term,
      })
      return request<{ items: CustomerFilter[] | null; total: number }>(
        'get',
        `/api/agents/customers?${params}`,
        undefined,
        signal
      )
    },
    enabled: open && !pending,
    staleTime: 60_000,
  })
  const select = (value?: CustomerFilter) => {
    props.onChange(value)
    setOpen(false)
  }
  const pages = Math.ceil((customers.data?.total ?? 0) / 8)
  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger
        render={
          <Button
            variant='outline'
            className='w-44 max-w-full justify-between'
          />
        }
      >
        <span className='truncate'>
          {props.value?.username ?? t('All assigned customers')}
        </span>
        <ChevronsUpDown className='text-muted-foreground' aria-hidden='true' />
      </PopoverTrigger>
      <PopoverContent
        align='end'
        className='max-h-[min(480px,70dvh)] max-w-[calc(100vw-2rem)] overflow-y-auto'
      >
        <PopoverTitle>{t('Customer')}</PopoverTitle>
        <Input
          placeholder={t('Search customers')}
          aria-label={t('Search customers')}
          value={search}
          maxLength={80}
          onChange={(e) => {
            setSearch(e.target.value)
            setPage(1)
          }}
        />
        <Button
          variant='ghost'
          className='justify-between'
          onClick={() => select()}
        >
          {t('All assigned customers')}
          {!props.value && <Check aria-hidden='true' />}
        </Button>
        <UsageNotice
          error={customers.error}
          retry={() => void customers.refetch()}
        />
        {(pending || customers.isLoading) && (
          <p role='status'>{t('Loading...')}</p>
        )}
        {!pending && customers.data?.total === 0 && (
          <p className='text-muted-foreground p-2'>{t('No results found.')}</p>
        )}
        {!pending && (
          <div className='grid min-w-0 gap-0.5'>
            {customers.data?.items?.map((row) => (
              <Button
                key={row.id}
                variant='ghost'
                className='min-w-0 justify-between'
                onClick={() => select({ id: row.id, username: row.username })}
              >
                <span className='truncate'>{row.username}</span>
                {row.id === props.value?.id && <Check aria-hidden='true' />}
              </Button>
            ))}
          </div>
        )}
        {!pending && pages > 1 && (
          <GroupPager page={page} total={pages} onChange={setPage} />
        )}
      </PopoverContent>
    </Popover>
  )
}
