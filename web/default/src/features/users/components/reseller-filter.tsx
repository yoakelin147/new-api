import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { Building2, Check, ChevronLeft, ChevronRight } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { api } from '@/lib/api'
import { useDebounce } from '@/hooks/use-debounce'
import { Button } from '@/components/ui/button'
import {
  Command,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
} from '@/components/ui/command'
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from '@/components/ui/popover'
import type { User } from '../types'

type Agent = Pick<User, 'id' | 'username' | 'display_name'>
const pageSize = 10

export function ResellerFilter(props: {
  value: string
  owner?: Pick<User, 'agent_username' | 'agent_name'>
  onChange: (id: string) => void
}) {
  const { t } = useTranslation()
  const [open, setOpen] = useState(false)
  const [search, setSearch] = useState('')
  const [page, setPage] = useState(1)
  const keyword = useDebounce(search.trim(), 300)
  const waiting = keyword !== search.trim()
  const agents = useQuery({
    queryKey: ['admin-reseller-options', keyword, page, t],
    enabled: open && !waiting,
    queryFn: async ({ signal }) => {
      const params = new URLSearchParams({
        q: keyword,
        p: String(page),
        page_size: String(pageSize),
      })
      const response = await api.get<{
        success: boolean
        data: { items: Agent[]; total: number }
        message?: string
      }>(`/api/admin/agents/?${params}`, { signal, skipBusinessError: true })
      if (!response.data.success)
        throw new Error(response.data.message || t('Request failed'))
      return response.data.data
    },
  })
  const pages = Math.ceil((agents.data?.total ?? 0) / pageSize)
  const select = (id: string) => {
    props.onChange(id)
    setOpen(false)
  }
  const owner = props.owner?.agent_name || props.owner?.agent_username
  const label = props.value
    ? `${owner || t('Reseller')} #${props.value}`
    : t('Customer reseller')
  return (
    <Popover
      open={open}
      onOpenChange={(next) => {
        if (next) {
          setSearch('')
          setPage(1)
        }
        setOpen(next)
      }}
    >
      <PopoverTrigger
        render={
          <Button
            type='button'
            size='sm'
            variant='outline'
            className='h-8 max-w-56 border-dashed'
            title={label}
          />
        }
      >
        <Building2 aria-hidden='true' />
        <span className='truncate'>{label}</span>
      </PopoverTrigger>
      <PopoverContent
        align='start'
        className='w-[min(20rem,calc(100vw-2rem))] overflow-hidden p-0'
      >
        <Command shouldFilter={false}>
          <CommandInput
            placeholder={t('Search resellers by name, username or ID')}
            value={search}
            maxLength={80}
            onValueChange={(value) => {
              setSearch(value)
              setPage(1)
            }}
          />
          <CommandList className='max-h-[min(18rem,45vh)]'>
            <CommandGroup>
              <CommandItem value='all' onSelect={() => select('')}>
                {t('All resellers')}
                {!props.value && (
                  <Check className='ms-auto' aria-hidden='true' />
                )}
              </CommandItem>
              {!waiting &&
                agents.data?.items?.map((agent) => (
                  <CommandItem
                    key={agent.id}
                    value={String(agent.id)}
                    onSelect={() => select(String(agent.id))}
                  >
                    <span className='min-w-0 truncate'>
                      {agent.display_name || agent.username}
                      {agent.display_name &&
                        agent.display_name !== agent.username && (
                          <span className='text-muted-foreground ms-1'>
                            @{agent.username}
                          </span>
                        )}
                    </span>
                    <span className='text-muted-foreground ms-auto shrink-0 tabular-nums'>
                      #{agent.id}
                    </span>
                    {props.value === String(agent.id) && (
                      <Check aria-hidden='true' />
                    )}
                  </CommandItem>
                ))}
            </CommandGroup>
            {(waiting || agents.isLoading) && (
              <p className='text-muted-foreground p-3 text-sm' role='status'>
                {t('Loading...')}
              </p>
            )}
            {agents.error && (
              <p className='text-destructive p-3 text-sm' role='alert'>
                {agents.error.message}
              </p>
            )}
            {!waiting && agents.data?.total === 0 && (
              <p className='text-muted-foreground p-3 text-sm'>
                {t('No results found.')}
              </p>
            )}
          </CommandList>
          {pages > 1 && (
            <div className='flex items-center justify-end gap-2 border-t p-1.5 text-xs tabular-nums'>
              {page} / {pages}
              <Button
                variant='ghost'
                size='icon-sm'
                disabled={waiting || page <= 1}
                aria-label={t('Previous')}
                onClick={() => setPage(page - 1)}
              >
                <ChevronLeft />
              </Button>
              <Button
                variant='ghost'
                size='icon-sm'
                disabled={waiting || page >= pages}
                aria-label={t('Next')}
                onClick={() => setPage(page + 1)}
              >
                <ChevronRight />
              </Button>
            </div>
          )}
        </Command>
      </PopoverContent>
    </Popover>
  )
}
