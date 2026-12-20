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
import { useMemo, useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { CalendarDays, Eye, RotateCcw, Search, Settings2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { useAuthStore } from '@/stores/auth-store'
import { useSystemConfigStore } from '@/stores/system-config-store'
import {
  formatNumber,
  formatTimestampForInput,
  formatTimestampToDate,
  formatTokens,
  parseTimestampFromInput,
} from '@/lib/format'
import { getFilterRange, PERIOD_OPTIONS } from '@/lib/report-period'
import { cn } from '@/lib/utils'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { ComboboxInput } from '@/components/ui/combobox-input'
import {
  DropdownMenu,
  DropdownMenuCheckboxItem,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuLabel,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { Empty, EmptyHeader, EmptyTitle } from '@/components/ui/empty'
import { Field, FieldLabel } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import {
  Pagination,
  PaginationContent,
  PaginationEllipsis,
  PaginationItem,
  PaginationLink,
} from '@/components/ui/pagination'
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from '@/components/ui/popover'
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Skeleton } from '@/components/ui/skeleton'
import { DataFreshnessIndicator } from '@/components/data-freshness-indicator'
import { StaticDataTable } from '@/components/data-table/static/static-data-table'
import { Main } from '@/components/layout'
import { getChannels, getGroups } from '@/features/channels/api'
import { ExportActions } from '@/features/export-history/export-actions'
import { profitExport } from '@/features/export-history/reports'
import { ModelBadge } from '@/features/usage-logs/components/model-badge'
import { getUsers } from '@/features/users/api'
import { getProfitStatistics } from './api'
import { profitMoney } from './money'
import { formatRatio } from './ratio-rules'
import { RatioSettingsDialog } from './ratio-settings-dialog'
import type {
  ProfitCostStatus,
  ProfitStatisticsData,
  ProfitStatisticsFilters,
  ProfitStatisticsPeriod,
  ProfitStatisticsRow,
  ProfitStatisticsType,
} from './types'

const DEFAULT_PAGE_SIZE = 20
const DEFAULT_DATA: ProfitStatisticsData = {
  page: 1,
  page_size: DEFAULT_PAGE_SIZE,
  total: 0,
  items: [],
  summary: {
    request_count: 0,
    prompt_tokens: 0,
    completion_tokens: 0,
    total_tokens: 0,
    customer_amount: 0,
    original_amount: 0,
    upstream_cost: 0,
    profit: 0,
    profit_rate: 0,
    unconfigured_rows: 0,
    unconfigured_amount: 0,
    estimated_rows: 0,
  },
  period: 'today',
  start_timestamp: 0,
  end_timestamp: 0,
}

const TYPE_OPTIONS: Array<{ value: ProfitStatisticsType; label: string }> = [
  { value: 'consume', label: 'Consumption' },
  { value: 'all', label: 'All Types' },
  { value: 'refund', label: 'Refund' },
]

type ProfitStatisticsColumnId =
  | 'date'
  | 'username'
  | 'group'
  | 'channel'
  | 'model'
  | 'tokens'
  | 'requests'
  | 'customerRatio'
  | 'upstreamRatio'
  | 'customerAmount'
  | 'originalAmount'
  | 'upstreamCost'
  | 'profit'
  | 'profitRate'
  | 'status'

type ProfitStatisticsColumnVisibility = Record<
  ProfitStatisticsColumnId,
  boolean
>
type PaginationItemData =
  | { type: 'page'; key: string; page: number }
  | { type: 'ellipsis'; key: string }

const DEFAULT_COLUMN_VISIBILITY: ProfitStatisticsColumnVisibility = {
  date: true,
  username: true,
  group: true,
  channel: true,
  model: true,
  tokens: true,
  requests: true,
  customerRatio: true,
  upstreamRatio: true,
  customerAmount: true,
  originalAmount: true,
  upstreamCost: true,
  profit: true,
  profitRate: true,
  status: true,
}

const COLUMN_TOGGLE_OPTIONS: Array<{
  id: ProfitStatisticsColumnId
  label: string
}> = [
  { id: 'date', label: 'Date' },
  { id: 'username', label: 'Username' },
  { id: 'group', label: 'Group' },
  { id: 'channel', label: 'Channel' },
  { id: 'model', label: 'Model' },
  { id: 'tokens', label: 'Tokens' },
  { id: 'requests', label: 'Requests' },
  { id: 'customerRatio', label: 'Customer Ratio' },
  { id: 'upstreamRatio', label: 'Upstream Ratio' },
  { id: 'customerAmount', label: 'Customer Consumption' },
  { id: 'originalAmount', label: 'Original Price' },
  { id: 'upstreamCost', label: 'Upstream Cost' },
  { id: 'profit', label: 'Profit' },
  { id: 'profitRate', label: 'Profit Rate' },
  { id: 'status', label: 'Cost Status' },
]

function defaultFilters(): ProfitStatisticsFilters {
  return {
    period: 'today',
    type: 'consume',
    model: '',
    group: '',
    username: '',
    channel: '',
    start_timestamp: undefined,
    end_timestamp: undefined,
  }
}

function formatRangeLabel(start: number, end: number) {
  if (!start || !end) return '-'
  return `${formatTimestampToDate(start).slice(0, 16)} ~ ${formatTimestampToDate(end).slice(0, 16)}`
}

function formatPercent(value: number | null | undefined) {
  if (value == null || !Number.isFinite(value)) return '-'
  return `${(value * 100).toFixed(2)}%`
}

function costStatusLabel(t: (key: string) => string, status: ProfitCostStatus) {
  switch (status) {
    case 'configured':
      return t('Configured')
    case 'estimated':
      return t('Estimated')
    default:
      return t('Not Configured')
  }
}

function getPaginationItems(
  currentPage: number,
  totalPages: number
): PaginationItemData[] {
  const visiblePages = new Set(
    [1, totalPages, currentPage - 1, currentPage, currentPage + 1].filter(
      (page) => page >= 1 && page <= totalPages
    )
  )
  const pages = [...visiblePages].sort((left, right) => left - right)
  const items: PaginationItemData[] = []
  let previousPage = 0

  for (const page of pages) {
    if (previousPage > 0 && page - previousPage > 1) {
      items.push({
        type: 'ellipsis',
        key: `ellipsis-${previousPage}-${page}`,
      })
    }
    items.push({ type: 'page', key: `page-${page}`, page })
    previousPage = page
  }

  return items
}

function DateRangePicker(props: {
  period: ProfitStatisticsPeriod
  start: number
  end: number
  onPeriodChange: (period: ProfitStatisticsPeriod) => void
  onRangeChange: (start: number, end: number) => void
}) {
  const { t } = useTranslation()
  const [open, setOpen] = useState(false)
  const [draftStart, setDraftStart] = useState('')
  const [draftEnd, setDraftEnd] = useState('')

  const handleOpenChange = (nextOpen: boolean) => {
    if (nextOpen) {
      setDraftStart(formatTimestampForInput(props.start))
      setDraftEnd(formatTimestampForInput(props.end))
    }
    setOpen(nextOpen)
  }

  const applyCustomRange = () => {
    const start = parseTimestampFromInput(draftStart)
    const end = parseTimestampFromInput(draftEnd)
    if (start <= 0 || end <= 0 || end < start) {
      toast.error(t('End time must be later than start time'))
      return
    }
    props.onRangeChange(start, end)
    setOpen(false)
  }

  return (
    <Popover open={open} onOpenChange={handleOpenChange}>
      <PopoverTrigger
        render={
          <Button
            type='button'
            variant='outline'
            className='h-9 min-w-0 flex-1 justify-start rounded-full px-3 font-normal tabular-nums lg:min-w-[480px]'
          />
        }
      >
        <CalendarDays data-icon='inline-start' />
        <span className='truncate'>
          {formatRangeLabel(props.start, props.end)}
        </span>
      </PopoverTrigger>
      <PopoverContent align='start' className='w-[min(430px,calc(100vw-2rem))]'>
        <div className='flex flex-col gap-3'>
          <div className='grid gap-2 sm:grid-cols-2'>
            <Field>
              <FieldLabel>{t('Start Time')}</FieldLabel>
              <Input
                type='datetime-local'
                value={draftStart}
                onChange={(event) => setDraftStart(event.target.value)}
                className='h-8 font-mono text-xs tabular-nums'
              />
            </Field>
            <Field>
              <FieldLabel>{t('End Time')}</FieldLabel>
              <Input
                type='datetime-local'
                value={draftEnd}
                onChange={(event) => setDraftEnd(event.target.value)}
                className='h-8 font-mono text-xs tabular-nums'
              />
            </Field>
          </div>
          <div className='grid grid-cols-2 gap-2 sm:grid-cols-5'>
            {PERIOD_OPTIONS.map((option) => (
              <Button
                key={option.value}
                type='button'
                variant={
                  props.period === option.value ? 'default' : 'secondary'
                }
                size='sm'
                className='h-8'
                onClick={() => {
                  props.onPeriodChange(option.value)
                  setOpen(false)
                }}
              >
                {t(option.label)}
              </Button>
            ))}
          </div>
          <Button
            type='button'
            variant={props.period === 'custom' ? 'default' : 'outline'}
            size='sm'
            className='h-8'
            onClick={applyCustomRange}
          >
            {t('Custom Range')}
          </Button>
        </div>
      </PopoverContent>
    </Popover>
  )
}

function SummaryBadge(props: {
  label: string
  value: string
  loading?: boolean
}) {
  return (
    <div className='bg-muted/60 flex min-w-[150px] flex-col gap-1 rounded-lg border px-3 py-2'>
      <span className='text-muted-foreground text-xs'>{props.label}</span>
      {props.loading ? (
        <Skeleton className='h-5 w-24' />
      ) : (
        <span className='text-sm font-semibold tabular-nums'>
          {props.value}
        </span>
      )}
    </div>
  )
}

function ColumnVisibilityMenu(props: {
  visibility: ProfitStatisticsColumnVisibility
  onVisibilityChange: (visibility: ProfitStatisticsColumnVisibility) => void
}) {
  const { t } = useTranslation()
  const [open, setOpen] = useState(false)

  const toggleColumn = (id: ProfitStatisticsColumnId, checked: boolean) => {
    props.onVisibilityChange({
      ...props.visibility,
      [id]: checked,
    })
  }

  return (
    <DropdownMenu modal={false} open={open} onOpenChange={setOpen}>
      <DropdownMenuTrigger
        render={
          <Button
            variant='outline'
            size='sm'
            className='rounded-full'
            onMouseEnter={() => setOpen(true)}
            onFocus={() => setOpen(true)}
          />
        }
      >
        <Eye data-icon='inline-start' />
        {t('View')}
      </DropdownMenuTrigger>
      <DropdownMenuContent
        align='end'
        className='w-48'
        onMouseEnter={() => setOpen(true)}
        onMouseLeave={() => setOpen(false)}
      >
        <DropdownMenuGroup>
          <DropdownMenuLabel>{t('Toggle columns')}</DropdownMenuLabel>
          {COLUMN_TOGGLE_OPTIONS.map((column) => (
            <DropdownMenuCheckboxItem
              key={column.id}
              checked={props.visibility[column.id]}
              onCheckedChange={(value) => toggleColumn(column.id, !!value)}
            >
              {t(column.label)}
            </DropdownMenuCheckboxItem>
          ))}
        </DropdownMenuGroup>
      </DropdownMenuContent>
    </DropdownMenu>
  )
}

function ProfitStatisticsTable(props: {
  formatMoney: ReturnType<typeof profitMoney>['format']
  data: ProfitStatisticsRow[]
  loading: boolean
  columnVisibility: ProfitStatisticsColumnVisibility
}) {
  const { t } = useTranslation()
  const { formatMoney } = props
  const columns = useMemo(
    () =>
      [
        {
          id: 'date',
          header: t('Date'),
          cell: (row: ProfitStatisticsRow) => row.date,
        },
        {
          id: 'username',
          header: t('Username'),
          cell: (row: ProfitStatisticsRow) => row.username || '-',
        },
        {
          id: 'group',
          header: t('Group'),
          cell: (row: ProfitStatisticsRow) => row.group || '-',
        },
        {
          id: 'channel',
          header: t('Channel'),
          cell: (row: ProfitStatisticsRow) =>
            row.channel_name
              ? `#${row.channel_id} ${row.channel_name}`
              : `#${row.channel_id}`,
        },
        {
          id: 'model',
          header: t('Model'),
          cell: (row: ProfitStatisticsRow) => (
            <ModelBadge modelName={row.model_name} />
          ),
        },
        {
          id: 'tokens',
          header: t('Tokens'),
          className: 'text-right',
          cellClassName: 'text-right tabular-nums',
          cell: (row: ProfitStatisticsRow) => (
            <span title={formatNumber(row.total_tokens)}>
              {formatTokens(row.total_tokens)}
            </span>
          ),
        },
        {
          id: 'requests',
          header: t('Requests'),
          className: 'text-right',
          cellClassName: 'text-right tabular-nums',
          cell: (row: ProfitStatisticsRow) => formatNumber(row.request_count),
        },
        {
          id: 'customerRatio',
          header: t('Customer Ratio'),
          className: 'text-right',
          cellClassName: 'text-right tabular-nums',
          cell: (row: ProfitStatisticsRow) => formatRatio(row.customer_ratio),
        },
        {
          id: 'upstreamRatio',
          header: t('Upstream Ratio'),
          className: 'text-right',
          cellClassName: 'text-right tabular-nums',
          cell: (row: ProfitStatisticsRow) => formatRatio(row.upstream_ratio),
        },
        {
          id: 'customerAmount',
          header: t('Customer Consumption'),
          className: 'text-right',
          cellClassName: 'text-right tabular-nums font-medium',
          cell: (row: ProfitStatisticsRow) => formatMoney(row.customer_amount),
        },
        {
          id: 'originalAmount',
          header: t('Original Price'),
          className: 'text-right',
          cellClassName: 'text-right tabular-nums',
          cell: (row: ProfitStatisticsRow) => formatMoney(row.original_amount),
        },
        {
          id: 'upstreamCost',
          header: t('Upstream Cost'),
          className: 'text-right',
          cellClassName: 'text-right tabular-nums',
          cell: (row: ProfitStatisticsRow) => formatMoney(row.upstream_cost),
        },
        {
          id: 'profit',
          header: t('Profit'),
          className: 'text-right',
          cellClassName: (row: ProfitStatisticsRow) =>
            cn(
              'text-right tabular-nums font-semibold',
              row.profit != null && row.profit < 0 && 'text-destructive'
            ),
          cell: (row: ProfitStatisticsRow) => formatMoney(row.profit),
        },
        {
          id: 'profitRate',
          header: t('Profit Rate'),
          className: 'text-right',
          cellClassName: 'text-right tabular-nums',
          cell: (row: ProfitStatisticsRow) => formatPercent(row.profit_rate),
        },
        {
          id: 'status',
          header: t('Cost Status'),
          cell: (row: ProfitStatisticsRow) => (
            <Badge
              variant={
                row.cost_status === 'configured' ? 'secondary' : 'outline'
              }
            >
              {costStatusLabel(t, row.cost_status)}
            </Badge>
          ),
        },
      ].filter(
        (column) =>
          props.columnVisibility[column.id as ProfitStatisticsColumnId]
      ),
    [props.columnVisibility, t, formatMoney]
  )

  if (props.loading) {
    return (
      <div className='flex flex-col gap-2 p-3'>
        {Array.from({ length: 8 }).map((_, index) => (
          <Skeleton key={index} className='h-10 w-full' />
        ))}
      </div>
    )
  }

  return (
    <StaticDataTable
      columns={columns}
      data={props.data}
      getRowKey={(row) =>
        `${row.date}-${row.username}-${row.group}-${row.channel_id}-${row.model_name}-${row.customer_ratio}`
      }
      emptyContent={
        <Empty>
          <EmptyHeader>
            <EmptyTitle>{t('No Profit Statistics Found')}</EmptyTitle>
          </EmptyHeader>
        </Empty>
      }
    />
  )
}

export function ProfitStatistics() {
  const currency = useSystemConfigStore((state) => state.config.currency)
  const money = useMemo(() => profitMoney(currency), [currency])
  const viewer = useAuthStore((state) => state.auth.user)
  const owner = `${viewer?.id}:${viewer?.role}`
  const { t } = useTranslation()
  const [page, setPage] = useState(1)
  const [searchVersion, setSearchVersion] = useState(0)
  const [draftFilters, setDraftFilters] = useState(defaultFilters)
  const [filters, setFilters] = useState(defaultFilters)
  const [settingsOpen, setSettingsOpen] = useState(false)
  const [columnVisibility, setColumnVisibility] =
    useState<ProfitStatisticsColumnVisibility>(DEFAULT_COLUMN_VISIBILITY)
  const draftRange = getFilterRange(draftFilters)
  const { data: filterChannelsResponse } = useQuery({
    queryKey: ['profit-statistics', owner, 'filter-channels'],
    queryFn: () => getChannels({ p: 0, page_size: 1000, id_sort: true }),
    staleTime: 300_000,
    refetchOnReconnect: false,
    refetchOnWindowFocus: false,
  })
  const { data: filterGroupsResponse } = useQuery({
    queryKey: ['profit-statistics', owner, 'filter-groups'],
    queryFn: getGroups,
    staleTime: 300_000,
    refetchOnReconnect: false,
    refetchOnWindowFocus: false,
  })
  const { data: filterUsersResponse } = useQuery({
    queryKey: ['profit-statistics', owner, 'filter-users'],
    queryFn: () => getUsers({ p: 1, page_size: 1000 }),
    staleTime: 300_000,
    refetchOnReconnect: false,
    refetchOnWindowFocus: false,
  })

  const { data, isLoading, isFetching, isPlaceholderData, dataUpdatedAt } =
    useQuery({
      queryKey: ['profit-statistics', owner, page, filters, searchVersion, t],
      queryFn: async () => {
        const result = await getProfitStatistics({
          page,
          pageSize: DEFAULT_PAGE_SIZE,
          filters,
        })
        if (!result.success) {
          toast.error(result.message || t('Failed to load profit statistics'), {
            id: result.message || t('Failed to load profit statistics'),
          })
          return DEFAULT_DATA
        }
        return result.data || DEFAULT_DATA
      },
      placeholderData: (previousData) => previousData,
      refetchOnMount: true,
      refetchOnReconnect: false,
      refetchOnWindowFocus: false,
      gcTime: 2 * 60 * 1000,
      staleTime: 2 * 60 * 1000,
    })

  const stats = data || DEFAULT_DATA
  const loadingContent = isLoading || (isFetching && !data)
  const filterChannels = useMemo(() => {
    const items = filterChannelsResponse?.success
      ? (filterChannelsResponse.data?.items ?? [])
      : []
    return [...items].sort((left, right) => left.id - right.id)
  }, [filterChannelsResponse])
  const filterSelectedChannel = filterChannels.find(
    (channel) => String(channel.id) === draftFilters.channel
  )
  const filterChannelOptions = useMemo(
    () =>
      filterChannels.map((channel) => ({
        value: String(channel.id),
        label: `#${channel.id} ${channel.name}`,
      })),
    [filterChannels]
  )
  const filterModelOptions = useMemo(() => {
    const models = new Set<string>()
    const sourceChannels = filterSelectedChannel
      ? [filterSelectedChannel]
      : filterChannels
    for (const channel of sourceChannels) {
      for (const model of channel.models.split(',')) {
        const trimmed = model.trim()
        if (trimmed) models.add(trimmed)
      }
    }
    return [...models].sort().map((model) => ({
      value: model,
      label: model,
    }))
  }, [filterChannels, filterSelectedChannel])
  const filterGroupOptions = useMemo(() => {
    const groups = new Set<string>()
    for (const group of filterGroupsResponse?.data ?? []) {
      const trimmed = group.trim()
      if (trimmed) groups.add(trimmed)
    }
    const sourceChannels = filterSelectedChannel
      ? [filterSelectedChannel]
      : filterChannels
    for (const channel of sourceChannels) {
      for (const group of channel.group.split(',')) {
        const trimmed = group.trim()
        if (trimmed) groups.add(trimmed)
      }
    }
    return [...groups].sort().map((group) => ({
      value: group,
      label: group,
    }))
  }, [filterChannels, filterGroupsResponse?.data, filterSelectedChannel])
  const filterUserOptions = useMemo(() => {
    const users = filterUsersResponse?.success
      ? (filterUsersResponse.data?.items ?? [])
      : []
    return [...users]
      .sort((left, right) => left.username.localeCompare(right.username))
      .map((user) => ({
        value: user.username,
        label:
          user.display_name && user.display_name !== user.username
            ? `${user.username} (${user.display_name})`
            : user.username,
      }))
  }, [filterUsersResponse])

  const updateDraft = (
    key: keyof ProfitStatisticsFilters,
    value: string | ProfitStatisticsPeriod | ProfitStatisticsType
  ) => {
    setDraftFilters((current) => ({ ...current, [key]: value }))
  }

  const handlePeriodChange = (period: ProfitStatisticsPeriod) => {
    setDraftFilters((current) => ({
      ...current,
      period,
      start_timestamp: undefined,
      end_timestamp: undefined,
    }))
  }

  const handleCustomRangeChange = (start: number, end: number) => {
    setDraftFilters((current) => ({
      ...current,
      period: 'custom',
      start_timestamp: start,
      end_timestamp: end,
    }))
  }

  const applyFilters = () => {
    setPage(1)
    setFilters({ ...draftFilters })
    setSearchVersion((value) => value + 1)
  }

  const resetFilters = () => {
    const next = defaultFilters()
    setPage(1)
    setDraftFilters(next)
    setFilters(next)
    setSearchVersion((value) => value + 1)
  }

  const activeTypeLabel =
    TYPE_OPTIONS.find((option) => option.value === draftFilters.type)?.label ||
    'Consumption'
  const totalPages = Math.max(1, Math.ceil(stats.total / DEFAULT_PAGE_SIZE))
  const pageStart = stats.total === 0 ? 0 : (page - 1) * DEFAULT_PAGE_SIZE + 1
  const pageEnd = Math.min(page * DEFAULT_PAGE_SIZE, stats.total)
  const paginationItems = getPaginationItems(page, totalPages)

  return (
    <Main className='bg-muted/30 p-3 sm:p-4'>
      <div className='bg-card flex min-h-0 flex-1 flex-col rounded-3xl border p-4 shadow-xs sm:p-6'>
        <div className='flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between'>
          <h1 className='text-2xl font-bold tracking-tight'>
            {t('Profit Statistics')}
          </h1>
          <Button
            type='button'
            variant='outline'
            className='rounded-full'
            onClick={() => setSettingsOpen(true)}
          >
            <Settings2 data-icon='inline-start' />
            {t('Upstream Ratio Settings')}
          </Button>
        </div>

        <div className='mt-5 rounded-2xl border p-3'>
          <div className='flex flex-col gap-3'>
            <div className='flex flex-col gap-2 lg:flex-row'>
              <DateRangePicker
                period={draftFilters.period}
                start={draftRange.start}
                end={draftRange.end}
                onPeriodChange={handlePeriodChange}
                onRangeChange={handleCustomRangeChange}
              />
              <Select
                value={draftFilters.type}
                onValueChange={(value) =>
                  updateDraft(
                    'type',
                    (value || 'consume') as ProfitStatisticsType
                  )
                }
              >
                <SelectTrigger className='h-9 flex-1 rounded-full lg:max-w-[260px]'>
                  <SelectValue>{t(activeTypeLabel)}</SelectValue>
                </SelectTrigger>
                <SelectContent alignItemWithTrigger={false}>
                  <SelectGroup>
                    {TYPE_OPTIONS.map((option) => (
                      <SelectItem key={option.value} value={option.value}>
                        {t(option.label)}
                      </SelectItem>
                    ))}
                  </SelectGroup>
                </SelectContent>
              </Select>
            </div>

            <div className='grid gap-2 sm:grid-cols-2 lg:grid-cols-4'>
              <ComboboxInput
                options={filterModelOptions}
                placeholder={t('Select or enter model name')}
                emptyText='No model found.'
                value={draftFilters.model}
                allowCustomValue
                onValueChange={(value) => updateDraft('model', value)}
                className='h-9 rounded-full'
              />
              <ComboboxInput
                options={filterGroupOptions}
                placeholder={t('Group')}
                value={draftFilters.group}
                emptyText='No group found.'
                allowCustomValue
                onValueChange={(value) => updateDraft('group', value)}
                className='h-9 rounded-full'
              />
              <ComboboxInput
                options={filterUserOptions}
                placeholder={t('Username')}
                value={draftFilters.username}
                emptyText='No user found.'
                allowCustomValue
                onValueChange={(value) => updateDraft('username', value)}
                className='h-9 rounded-full'
              />
              <ComboboxInput
                options={filterChannelOptions}
                placeholder={t('Select or enter channel ID')}
                value={draftFilters.channel}
                emptyText='No channels found'
                allowCustomValue
                onValueChange={(value) => updateDraft('channel', value)}
                className='h-9 rounded-full'
              />
            </div>

            <div className='flex flex-col gap-3 lg:flex-row lg:items-end lg:justify-between'>
              <div className='flex flex-wrap items-center gap-2'>
                <SummaryBadge
                  label={t('Customer Consumption')}
                  value={money.format(stats.summary.customer_amount)}
                  loading={loadingContent}
                />
                <SummaryBadge
                  label={t('Upstream Cost')}
                  value={money.format(stats.summary.upstream_cost)}
                  loading={loadingContent}
                />
                <SummaryBadge
                  label={t('Profit')}
                  value={money.format(stats.summary.profit)}
                  loading={loadingContent}
                />
                <SummaryBadge
                  label={t('Profit Rate')}
                  value={formatPercent(stats.summary.profit_rate)}
                  loading={loadingContent}
                />
                <SummaryBadge
                  label={t('Requests')}
                  value={formatNumber(stats.summary.request_count)}
                  loading={loadingContent}
                />
                <DataFreshnessIndicator updatedAt={dataUpdatedAt} />
              </div>
              <div className='flex flex-wrap justify-start gap-2 lg:justify-end'>
                <ExportActions
                  module='profit'
                  disabled={isFetching || isPlaceholderData}
                  generate={(record) =>
                    profitExport(stats, filters, money, record)
                  }
                />
                <Button
                  variant='outline'
                  size='sm'
                  className='rounded-full'
                  onClick={resetFilters}
                >
                  <RotateCcw data-icon='inline-start' />
                  {t('Reset')}
                </Button>
                <Button
                  size='sm'
                  className='rounded-full'
                  onClick={applyFilters}
                >
                  <Search data-icon='inline-start' />
                  {t('Search')}
                </Button>
                <ColumnVisibilityMenu
                  visibility={columnVisibility}
                  onVisibilityChange={setColumnVisibility}
                />
              </div>
            </div>
          </div>
        </div>

        <div className='mt-4 min-h-0 flex-1 overflow-auto rounded-2xl border'>
          <ProfitStatisticsTable
            formatMoney={money.format}
            data={stats.items}
            loading={loadingContent}
            columnVisibility={columnVisibility}
          />
        </div>

        <div className='mt-3 flex flex-col gap-2 text-sm sm:flex-row sm:items-center sm:justify-between'>
          <span className='text-muted-foreground tabular-nums'>
            共 {formatNumber(stats.total)} 条，每页 {DEFAULT_PAGE_SIZE} 条，当前{' '}
            {formatNumber(pageStart)}-{formatNumber(pageEnd)}
          </span>
          <Pagination className='mx-0 w-auto justify-end'>
            <PaginationContent>
              {paginationItems.map((item) => (
                <PaginationItem key={item.key}>
                  {item.type === 'ellipsis' ? (
                    <PaginationEllipsis />
                  ) : (
                    <PaginationLink
                      href='#'
                      isActive={item.page === page}
                      onClick={(event) => {
                        event.preventDefault()
                        setPage(item.page)
                      }}
                    >
                      {item.page}
                    </PaginationLink>
                  )}
                </PaginationItem>
              ))}
            </PaginationContent>
          </Pagination>
        </div>
      </div>
      <RatioSettingsDialog
        key={owner}
        owner={owner}
        channels={filterChannels}
        channelOptions={filterChannelOptions}
        open={settingsOpen}
        onOpenChange={setSettingsOpen}
      />
    </Main>
  )
}
