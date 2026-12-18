import { useMemo, useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { Autocomplete } from '@base-ui/react/autocomplete'
import { ChevronsUpDown } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { useAuthStore } from '@/stores/auth-store'
import { useIsAdmin } from '@/hooks/use-admin'
import { useDebounce } from '@/hooks/use-debounce'
import { Input } from '@/components/ui/input'
import { getAdminCostOptions } from './api'
import type {
  BillOptions,
  CostFilterField,
  CostStatisticsFilters,
  CostStatisticsRow,
} from './types'

type Option = { value: string; label: string }

export function CostFilterInput(props: {
  id?: string
  field: CostFilterField
  label: string
  value: string
  local?: string[]
  channel?: string
  agent?: string
  onChange: (value: string) => void
}) {
  const { t } = useTranslation()
  const [open, setOpen] = useState(false)
  const admin = useIsAdmin()
  const viewer = useAuthStore((state) => state.auth.user)
  const remote = admin && props.field !== 'token'
  const term = props.value.trim()
  const keyword = useDebounce(term, 300)
  const channel =
    props.field === 'model' || props.field === 'group'
      ? props.channel
      : undefined
  const agent = props.field === 'username' ? props.agent : undefined
  const waiting = remote && term !== keyword
  const catalog = useQuery({
    queryKey: [
      'cost-filter-options',
      viewer?.id,
      viewer?.role,
      props.field,
      keyword,
      channel,
      agent,
    ],
    queryFn: ({ signal }) =>
      getAdminCostOptions(
        { field: props.field, q: keyword, channel, agent_id: agent },
        signal
      ),
    enabled: remote && open && !waiting && keyword.length <= 255,
    staleTime: 60_000,
    gcTime: 120_000,
    retry: false,
    refetchOnWindowFocus: false,
  })
  const items = useMemo(() => {
    const result = new Map<string, Option>()
    const search = term.toLowerCase()
    if (!channel && props.local) {
      for (const name of props.local) {
        if (name && name.toLowerCase().includes(search))
          result.set(name, { value: name, label: name })
        if (result.size >= 50) break
      }
    }
    if (remote && !waiting) {
      for (const item of catalog.data ?? []) result.set(item.value, item)
    }
    return Array.from(result.values())
  }, [catalog.data, remote, waiting, term, channel, props.local])
  const loading = waiting || catalog.isFetching
  return (
    <Autocomplete.Root<Option>
      items={items}
      value={props.value}
      onValueChange={props.onChange}
      itemToStringValue={(option) => option.value}
      mode='none'
      openOnInputClick
      open={open}
      onOpenChange={setOpen}
    >
      <div className='relative min-w-0'>
        <Autocomplete.Input
          id={props.id}
          aria-label={props.label}
          placeholder={props.label}
          autoComplete='off'
          render={<Input className='h-9 rounded-full pe-9' />}
          onFocus={() => setOpen(true)}
          onBlur={() => {
            if (term !== props.value) props.onChange(term)
          }}
        />
        <ChevronsUpDown
          aria-hidden='true'
          className='text-muted-foreground pointer-events-none absolute end-3 top-1/2 size-4 -translate-y-1/2'
        />
      </div>
      <Autocomplete.Portal>
        <Autocomplete.Positioner
          sideOffset={5}
          align='start'
          className='isolate z-50'
        >
          <Autocomplete.Popup className='bg-popover text-popover-foreground ring-foreground/10 w-(--anchor-width) max-w-(--available-width) overflow-hidden rounded-lg shadow-md ring-1'>
            <Autocomplete.Empty className='text-muted-foreground px-3 py-4 text-center text-sm empty:hidden'>
              {loading ? t('Loading...') : t('No results found.')}
            </Autocomplete.Empty>
            <Autocomplete.List className='max-h-[min(220px,var(--available-height))] overflow-y-auto overscroll-contain p-1 data-empty:p-0'>
              {(option: Option) => (
                <Autocomplete.Item
                  key={option.value}
                  value={option}
                  title={option.label}
                  className='data-highlighted:bg-accent data-highlighted:text-accent-foreground cursor-pointer truncate rounded-md px-2 py-1.5 text-sm'
                >
                  {option.label}
                </Autocomplete.Item>
              )}
            </Autocomplete.List>
          </Autocomplete.Popup>
        </Autocomplete.Positioner>
      </Autocomplete.Portal>
    </Autocomplete.Root>
  )
}

export function CostFilters(props: {
  filters: CostStatisticsFilters
  options?: BillOptions
  rows: CostStatisticsRow[]
  onChange: (key: CostFilterField, value: string) => void
}) {
  const { t } = useTranslation()
  const admin = useIsAdmin()
  const scoped = useMemo(
    () => ({
      model: props.options?.model ?? props.rows.map((row) => row.model_name),
      group: props.options?.group ?? props.rows.map((row) => row.group),
      token: props.options?.token ?? props.rows.map((row) => row.token_name),
    }),
    [props.options, props.rows]
  )
  const fields: [CostFilterField, string][] = [
    ['model', t('Model')],
    ['token', t('Token Name')],
    ['group', t('Group')],
  ]
  if (admin)
    fields.push(
      ['agent_id', t('Reseller ID')],
      ['username', t('Username')],
      ['channel', t('Channel ID')]
    )
  return (
    <div className='grid gap-2 sm:grid-cols-3 @min-[1200px]/content:grid-cols-[repeat(auto-fit,minmax(165px,1fr))]'>
      {fields.map(([field, label]) => (
        <CostFilterInput
          key={field}
          field={field}
          label={label}
          local={
            field === 'model' || field === 'token' || field === 'group'
              ? scoped[field]
              : undefined
          }
          value={props.filters[field] ?? ''}
          channel={props.filters.channel?.trim()}
          agent={props.filters.agent_id?.trim()}
          onChange={(value) => props.onChange(field, value)}
        />
      ))}
    </div>
  )
}
