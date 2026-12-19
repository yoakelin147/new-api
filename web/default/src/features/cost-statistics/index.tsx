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
import {
  CalendarDays,
  ChevronDown,
  ChevronsUpDown,
  Eye,
  KeyRound,
  RotateCcw,
  Search,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { useAuthStore } from '@/stores/auth-store'
import {
  formatLogQuota,
  formatNumber,
  formatTimestampForInput,
  formatTimestampToDate,
  formatTokens,
  parseTimestampFromInput,
} from '@/lib/format'
import { getFilterRange, PERIOD_OPTIONS } from '@/lib/report-period'
import { ROLE } from '@/lib/roles'
import { cn } from '@/lib/utils'
import { useIsAdmin } from '@/hooks/use-admin'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  DropdownMenu,
  DropdownMenuCheckboxItem,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuLabel,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import {
  Empty,
  EmptyDescription,
  EmptyHeader,
  EmptyTitle,
} from '@/components/ui/empty'
import { Input } from '@/components/ui/input'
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
import { SearchableSubjectSelect } from '@/components/searchable-subject-select'
import { ExportActions } from '@/features/export-history/export-actions'
import { costExport } from '@/features/export-history/reports'
import {
  getAgentCustomerLogUsers,
  getManagedLogUsers,
} from '@/features/usage-logs/api'
import { ModelBadge } from '@/features/usage-logs/components/model-badge'
import { managedCustomerOption } from '@/features/usage-logs/lib/utils'
import { getCostStatistics } from './api'
import { CostFilters } from './cost-filters'
import { isValidFilterId } from './lib/filter-id'
import {
  MAX_NON_ADMIN_CUSTOM_RANGE_SECONDS,
  validateCostStatisticsCustomRange,
} from './time-range'
import type {
  CostStatisticsData,
  CostStatisticsFilters,
  CostStatisticsPeriod,
  CostStatisticsRow,
  CostStatisticsSubject,
  CostStatisticsType,
} from './types'

const DEFAULT_PAGE_SIZE = 20
const VIDEO_PHASE_LABELS: Record<string, string> = {
  precharge: 'Video precharge',
  settlement: 'Video settlement',
  refund: 'Video refund',
  unresolved: 'Video usage pending',
}
const DEFAULT_DATA: CostStatisticsData = {
  page: 1,
  page_size: DEFAULT_PAGE_SIZE,
  total: 0,
  items: [],
  summary: {
    quota: 0,
    request_count: 0,
    prompt_tokens: 0,
    completion_tokens: 0,
    total_tokens: 0,
  },
  period: 'today',
  granularity: 'day',
  start_timestamp: 0,
  end_timestamp: 0,
}

const TYPE_OPTIONS: Array<{ value: CostStatisticsType; label: string }> = [
  { value: 'all', label: 'All Types' },
  { value: 'consume', label: 'Consumption' },
  { value: 'refund', label: 'Refund' },
]

type CostStatisticsColumnId =
  | 'date'
  | 'user'
  | 'token'
  | 'model'
  | 'tokens'
  | 'requests'
  | 'duration'
  | 'groupRatio'
  | 'original'
  | 'agentCost'
  | 'cost'

type CostStatisticsColumnVisibility = Record<CostStatisticsColumnId, boolean>

const DEFAULT_COLUMN_VISIBILITY: CostStatisticsColumnVisibility = {
  date: true,
  user: true,
  token: true,
  model: true,
  tokens: true,
  requests: true,
  duration: false,
  groupRatio: true,
  original: true,
  agentCost: true,
  cost: true,
}

const COLUMN_TOGGLE_OPTIONS: Array<{
  id: CostStatisticsColumnId
  label: string
}> = [
  { id: 'date', label: 'Date' },
  { id: 'token', label: 'Token' },
  { id: 'model', label: 'Model' },
  { id: 'tokens', label: 'Tokens' },
  { id: 'requests', label: 'Requests' },
  { id: 'duration', label: 'Duration' },
  { id: 'groupRatio', label: 'Group Ratio' },
  { id: 'original', label: 'Original Price' },
  { id: 'cost', label: 'Cost' },
]

function defaultFilters(): CostStatisticsFilters {
  return {
    period: 'today',
    granularity: 'day',
    type: 'all',
    model: '',
    token: '',
    group: '',
    username: '',
    channel: '',
    start_timestamp: undefined,
    end_timestamp: undefined,
  }
}

function getLogTypeLabel(t: (key: string) => string, type: number) {
  if (type === 6) return t('Refund')
  return t('Consumption')
}

function formatGroupRatio(value: number) {
  if (!Number.isFinite(value)) return '-'
  return `${new Intl.NumberFormat(undefined, { minimumFractionDigits: 2, maximumFractionDigits: 8 }).format(value)}x`
}

function formatDuration(seconds: number) {
  if (!seconds) return '-'
  if (seconds < 60) return `${seconds}s`
  const minutes = Math.floor(seconds / 60)
  const restSeconds = seconds % 60
  if (minutes < 60)
    return restSeconds ? `${minutes}m ${restSeconds}s` : `${minutes}m`
  const hours = Math.floor(minutes / 60)
  const restMinutes = minutes % 60
  return restMinutes ? `${hours}h ${restMinutes}m` : `${hours}h`
}

function formatRangeLabel(start: number, end: number) {
  if (!start || !end) return '-'
  return `${formatTimestampToDate(start).slice(0, 16)} ~ ${formatTimestampToDate(end).slice(0, 16)}`
}

function HeaderLabel(props: { children: React.ReactNode; align?: 'right' }) {
  return (
    <span
      className={cn(
        'inline-flex items-center gap-1',
        props.align === 'right' && 'justify-end'
      )}
    >
      {props.children}
      <ChevronsUpDown className='text-muted-foreground size-3.5' />
    </span>
  )
}

function SummaryBadge(props: {
  label: string
  value: string
  loading: boolean
}) {
  return (
    <Badge
      variant='outline'
      className='bg-background h-7 rounded-full px-2.5 font-normal shadow-none'
    >
      <span className='text-muted-foreground'>{props.label}</span>
      <span className='font-mono font-semibold tabular-nums'>
        {props.loading ? <Skeleton className='h-3.5 w-12' /> : props.value}
      </span>
    </Badge>
  )
}

function ColumnVisibilityMenu(props: {
  visibility: CostStatisticsColumnVisibility
  onVisibilityChange: (visibility: CostStatisticsColumnVisibility) => void
}) {
  const { t } = useTranslation()
  const [open, setOpen] = useState(false)

  const toggleColumn = (id: CostStatisticsColumnId, checked: boolean) => {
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
        className='w-40'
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

function DateRangePicker(props: {
  period: CostStatisticsPeriod
  start: number
  end: number
  maxCustomRangeSeconds?: number
  onPeriodChange: (period: CostStatisticsPeriod) => void
  onRangeChange: (start: number, end: number) => void
}) {
  const { t } = useTranslation()
  const [open, setOpen] = useState(false)
  const [draftStart, setDraftStart] = useState('')
  const [draftEnd, setDraftEnd] = useState('')
  const activeLabel =
    props.period === 'custom'
      ? 'Custom Range'
      : PERIOD_OPTIONS.find((option) => option.value === props.period)?.label ||
        'Today'

  const handleOpenChange = (nextOpen: boolean) => {
    if (nextOpen) {
      setDraftStart(formatTimestampForInput(props.start))
      setDraftEnd(formatTimestampForInput(props.end))
    }
    setOpen(nextOpen)
  }

  const handlePeriodChange = (period: CostStatisticsPeriod) => {
    props.onPeriodChange(period)
    setOpen(false)
  }

  const applyCustomRange = () => {
    const start = parseTimestampFromInput(draftStart)
    const end = parseTimestampFromInput(draftEnd)
    const validationError = validateCostStatisticsCustomRange(
      start,
      end,
      props.maxCustomRangeSeconds
    )
    if (
      validationError === 'invalid_time' ||
      validationError === 'end_before_start'
    ) {
      toast.error(t('End time must be later than start time'))
      return
    }
    if (validationError === 'range_too_long') {
      toast.error(t('Custom range cannot exceed 31 days'))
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
      <PopoverContent align='start' className='w-[min(420px,calc(100vw-2rem))]'>
        <div className='flex flex-col gap-3'>
          <div className='grid gap-2 sm:grid-cols-[1fr_auto_1fr] sm:items-end'>
            <div className='flex flex-col gap-1.5'>
              <div className='text-muted-foreground text-xs'>
                {t('Start Time')}
              </div>
              <Input
                type='datetime-local'
                value={draftStart}
                onChange={(event) => setDraftStart(event.target.value)}
                className='h-8 font-mono text-xs tabular-nums'
              />
            </div>
            <span className='text-muted-foreground hidden pb-2 text-xs sm:block'>
              ~
            </span>
            <div className='flex flex-col gap-1.5'>
              <div className='text-muted-foreground text-xs'>
                {t('End Time')}
              </div>
              <Input
                type='datetime-local'
                value={draftEnd}
                onChange={(event) => setDraftEnd(event.target.value)}
                className='h-8 font-mono text-xs tabular-nums'
              />
            </div>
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
                onClick={() => handlePeriodChange(option.value)}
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
          <div className='text-muted-foreground text-xs'>{t(activeLabel)}</div>
        </div>
      </PopoverContent>
    </Popover>
  )
}

function PaginationControls(props: {
  page: number
  pageSize: number
  total: number
  onPageChange: (page: number) => void
}) {
  const { t } = useTranslation()
  const totalPages = Math.max(1, Math.ceil(props.total / props.pageSize))
  const pages = Array.from({ length: Math.min(totalPages, 3) }, (_, index) => {
    const start = Math.max(1, Math.min(props.page - 1, totalPages - 2))
    return start + index
  }).filter((page) => page <= totalPages)

  return (
    <div className='flex flex-wrap items-center justify-end gap-2 text-sm'>
      <span className='text-muted-foreground'>
        {t('Total')}:{' '}
        <span className='text-foreground'>{formatNumber(props.total)}</span>
      </span>
      <span className='text-muted-foreground'>{t('Rows per page')}</span>
      <Select value={String(props.pageSize)} onValueChange={() => undefined}>
        <SelectTrigger size='sm' className='h-9 w-[76px] rounded-full'>
          <SelectValue>{props.pageSize}</SelectValue>
        </SelectTrigger>
        <SelectContent alignItemWithTrigger={false}>
          <SelectGroup>
            <SelectItem value={String(props.pageSize)}>
              {props.pageSize}
            </SelectItem>
          </SelectGroup>
        </SelectContent>
      </Select>
      <Button
        variant='ghost'
        size='icon'
        className='rounded-full'
        disabled={props.page <= 1}
        onClick={() => props.onPageChange(1)}
      >
        «
      </Button>
      <Button
        variant='ghost'
        size='icon'
        className='rounded-full'
        disabled={props.page <= 1}
        onClick={() => props.onPageChange(props.page - 1)}
      >
        ‹
      </Button>
      {pages.map((page) => (
        <Button
          key={page}
          variant={page === props.page ? 'default' : 'ghost'}
          size='icon'
          className='rounded-full font-mono tabular-nums'
          onClick={() => props.onPageChange(page)}
        >
          {page}
        </Button>
      ))}
      <Button
        variant='ghost'
        size='icon'
        className='rounded-full'
        disabled={props.page >= totalPages}
        onClick={() => props.onPageChange(props.page + 1)}
      >
        ›
      </Button>
      <Button
        variant='ghost'
        size='icon'
        className='rounded-full'
        disabled={props.page >= totalPages}
        onClick={() => props.onPageChange(totalPages)}
      >
        »
      </Button>
    </div>
  )
}

function CostStatisticsTable(props: {
  data: CostStatisticsRow[]
  loading: boolean
  columnVisibility: CostStatisticsColumnVisibility
  showUserColumn: boolean
  showAgentCost: boolean
}) {
  const { t } = useTranslation()
  const columns = useMemo(
    () =>
      [
        {
          id: 'date',
          header: <HeaderLabel>{t('Date')}</HeaderLabel>,
          className: 'w-[120px]',
          cell: (row: CostStatisticsRow) => (
            <div className='flex flex-col gap-1'>
              <span className='font-mono tabular-nums'>{row.date}</span>
              <span className='text-primary text-xs'>
                {getLogTypeLabel(t, row.type)}
              </span>
            </div>
          ),
        },
        ...(props.showUserColumn
          ? [
              {
                id: 'user',
                header: <HeaderLabel>{t('User')}</HeaderLabel>,
                className: 'min-w-[150px]',
                cell: (row: CostStatisticsRow) => (
                  <span className='block max-w-[180px] truncate'>
                    {row.username || '-'}
                  </span>
                ),
              },
            ]
          : []),
        {
          id: 'token',
          header: <HeaderLabel>{t('Token')}</HeaderLabel>,
          className: 'min-w-[180px]',
          cell: (row: CostStatisticsRow) => (
            <div className='flex min-w-0 flex-col gap-1'>
              <div>
                <Badge
                  variant='outline'
                  className='bg-background max-w-full rounded-full font-medium'
                >
                  <KeyRound className='size-3.5' />
                  <span className='truncate'>{row.token_name || '-'}</span>
                </Badge>
              </div>
              <span className='text-muted-foreground truncate text-xs'>
                {row.group || (row.token_id > 0 ? `#${row.token_id}` : '-')}
              </span>
            </div>
          ),
        },
        {
          id: 'model',
          header: <HeaderLabel>{t('Model')}</HeaderLabel>,
          className: 'min-w-[220px]',
          cell: (row: CostStatisticsRow) =>
            row.model_name ? <ModelBadge modelName={row.model_name} /> : '-',
        },
        {
          id: 'tokens',
          header: <HeaderLabel>{t('Tokens')}</HeaderLabel>,
          className: 'w-[180px]',
          cell: (row: CostStatisticsRow) => (
            <div className='flex flex-col gap-1 font-mono tabular-nums'>
              {row.video_has_reference != null ? (
                <>
                  <span className='text-xs'>
                    {row.video_resolution || '-'} ·{' '}
                    {t(
                      row.video_has_reference
                        ? 'With reference video'
                        : 'Without reference video'
                    )}
                  </span>
                  <span>
                    {t(
                      row.billing_phase === 'precharge'
                        ? 'Estimated video tokens'
                        : 'Billed video tokens'
                    )}
                    :{' '}
                    {formatNumber(
                      row.billing_phase === 'precharge'
                        ? row.video_estimated_tokens || 0
                        : row.video_tokens || 0
                    )}
                  </span>
                </>
              ) : (
                <>
                  <span
                    title={`${formatNumber(row.prompt_tokens)} / ${formatNumber(row.completion_tokens)}`}
                  >
                    {formatTokens(row.prompt_tokens)} /{' '}
                    {formatTokens(row.completion_tokens)}
                  </span>
                  {row.total_tokens > 0 && (
                    <span
                      className='text-muted-foreground text-xs'
                      title={formatNumber(row.total_tokens)}
                    >
                      {formatTokens(row.total_tokens)}
                    </span>
                  )}
                </>
              )}
            </div>
          ),
        },
        {
          id: 'requests',
          header: <HeaderLabel>{t('Requests')}</HeaderLabel>,
          className: 'w-[120px]',
          cell: (row: CostStatisticsRow) => (
            <div className='flex flex-col gap-1'>
              <span>{formatNumber(row.request_count)}</span>
              {row.billing_phase && (
                <span className='text-muted-foreground text-xs'>
                  {t(
                    VIDEO_PHASE_LABELS[row.billing_phase] || row.billing_phase
                  )}
                  {row.billing_phase === 'settlement' &&
                    ` · ${formatNumber(row.video_settlement_count || 0)}`}
                </span>
              )}
            </div>
          ),
        },
        {
          id: 'duration',
          header: <HeaderLabel>{t('Duration')}</HeaderLabel>,
          className: 'w-[120px]',
          cell: (row: CostStatisticsRow) =>
            formatDuration(row.use_time_seconds),
        },
        {
          id: 'groupRatio',
          header: <HeaderLabel>{t('Group Ratio')}</HeaderLabel>,
          className: 'w-[150px]',
          cell: (row: CostStatisticsRow) => (
            <Badge
              variant='outline'
              className='bg-background rounded-full font-mono'
            >
              {formatGroupRatio(row.group_ratio)}
            </Badge>
          ),
        },
        {
          id: 'original',
          header: (
            <HeaderLabel align='right'>{t('Original Price')}</HeaderLabel>
          ),
          className: 'w-[160px] text-right',
          cellClassName: 'text-right',
          cell: (row: CostStatisticsRow) => (
            <span className='font-mono tabular-nums'>
              {formatLogQuota(row.original_quota ?? 0)}
            </span>
          ),
        },
        {
          id: 'agentCost',
          header: (
            <HeaderLabel align='right'>
              {t('Contract rate / amount')}
            </HeaderLabel>
          ),
          className: 'w-[190px] text-right',
          cellClassName: 'text-right',
          cell: (row: CostStatisticsRow) =>
            row.agent_own ? (
              t('Reseller own usage')
            ) : row.agent_cost_ratio == null &&
              row.agent_cost_quota == null &&
              !row.agent_pending ? (
              '—'
            ) : (
              <div className='grid justify-items-end gap-1'>
                <Badge variant='outline' className='font-mono'>
                  {formatGroupRatio(row.agent_cost_ratio ?? 0)}
                </Badge>
                <span className='text-muted-foreground text-xs'>
                  {row.agent_pending
                    ? t('Pending settlement')
                    : formatLogQuota(row.agent_cost_quota ?? 0)}
                </span>
              </div>
            ),
        },
        {
          id: 'cost',
          header: <HeaderLabel align='right'>{t('Deduction')}</HeaderLabel>,
          className: 'w-[160px] text-right',
          cellClassName: 'text-right',
          cell: (row: CostStatisticsRow) => (
            <Badge
              variant='secondary'
              className='rounded-full font-mono font-semibold tabular-nums'
            >
              {formatLogQuota(row.quota)}
            </Badge>
          ),
        },
      ].filter(
        (column) =>
          props.columnVisibility[column.id as CostStatisticsColumnId] &&
          (column.id !== 'agentCost' || props.showAgentCost)
      ),
    [props.columnVisibility, props.showUserColumn, props.showAgentCost, t]
  )

  if (props.loading) {
    return (
      <div className='flex flex-col gap-2 p-3'>
        {Array.from({ length: 8 }).map((_, index) => (
          <Skeleton key={index} className='h-12 w-full' />
        ))}
      </div>
    )
  }

  return (
    <StaticDataTable
      data={props.data}
      columns={columns}
      className='overflow-visible rounded-none border-0 [&_[data-slot=table-container]]:overflow-visible'
      tableClassName='min-w-[980px] [&_th]:sticky [&_th]:top-0 [&_th]:z-20 [&_th]:bg-card [&_th]:shadow-[0_1px_0_var(--border)]'
      headerRowClassName='bg-card hover:bg-card'
      getRowKey={(row, index) =>
        [
          row.date,
          row.type,
          row.token_id,
          row.token_name,
          row.model_name,
          row.group,
          row.username,
          row.channel_id,
          index,
        ].join(':')
      }
      getRowClassName={() => 'h-[66px]'}
      emptyContent={
        <Empty className='border-0'>
          <EmptyHeader>
            <EmptyTitle>{t('No Cost Statistics Found')}</EmptyTitle>
            <EmptyDescription>
              {t('No cost statistics match the current filters.')}
            </EmptyDescription>
          </EmptyHeader>
        </Empty>
      }
    />
  )
}

type CostViewOptions = {
  initialSubject?: CostStatisticsSubject
  agentId?: number
}

export function CostStatistics({
  initialSubject,
  agentId,
}: CostViewOptions = {}) {
  const user = useAuthStore((state) => state.auth.user)
  return (
    <CostStatisticsView
      key={`${user?.id ?? 0}:${user?.role ?? 0}:${initialSubject ?? ''}:${agentId ?? ''}`}
      initialSubject={initialSubject}
      agentId={agentId}
    />
  )
}

function CostStatisticsView({ initialSubject, agentId }: CostViewOptions) {
  const { t } = useTranslation()
  const isAdmin = useIsAdmin()
  const user = useAuthStore((state) => state.auth.user)
  const userRole = user?.role
  const canViewCustomerBills =
    userRole === ROLE.SALES || userRole === ROLE.AGENT
  const [page, setPage] = useState(1)
  const [searchVersion, setSearchVersion] = useState(0)
  const [expanded, setExpanded] = useState(isAdmin && agentId != null)
  const [draftFilters, setDraftFilters] = useState<CostStatisticsFilters>(
    () => ({
      ...defaultFilters(),
      agent_id: isAdmin && agentId ? String(agentId) : undefined,
    })
  )
  const [filters, setFilters] = useState(draftFilters)
  const [columnVisibility, setColumnVisibility] =
    useState<CostStatisticsColumnVisibility>(DEFAULT_COLUMN_VISIBILITY)
  const [subject, setSubject] = useState<CostStatisticsSubject>(
    isAdmin
      ? 'all'
      : userRole === ROLE.AGENT
        ? (initialSubject ?? 'self')
        : 'self'
  )

  const managedUsersQuery = useQuery({
    queryKey: ['managed-log-users', user?.id, userRole],
    queryFn: isAdmin ? getAgentCustomerLogUsers : getManagedLogUsers,
    enabled:
      isAdmin || (canViewCustomerBills && initialSubject !== 'reconciliation'),
    refetchOnReconnect: false,
    refetchOnWindowFocus: false,
  })

  const { data, isLoading, isFetching, isPlaceholderData, dataUpdatedAt } =
    useQuery({
      queryKey: [
        'cost-statistics',
        user?.id,
        userRole,
        isAdmin,
        subject,
        page,
        filters,
        searchVersion,
        t,
      ],
      queryFn: async () => {
        const result = await getCostStatistics({
          isAdmin,
          page,
          pageSize: DEFAULT_PAGE_SIZE,
          filters,
          subject,
        })
        if (!result.success) {
          toast.error(result.message || t('Failed to load cost statistics'), {
            id: result.message || t('Failed to load cost statistics'),
          })
          return DEFAULT_DATA
        }
        return result.data || DEFAULT_DATA
      },
      placeholderData: (previousData, previousQuery) =>
        previousQuery?.queryKey[4] === subject ? previousData : undefined,
      refetchOnMount: true,
      refetchOnReconnect: false,
      refetchOnWindowFocus: false,
      gcTime: 2 * 60 * 1000,
      staleTime: 2 * 60 * 1000,
    })

  const stats = data || DEFAULT_DATA
  const loadingContent = isLoading || isPlaceholderData
  let historyModule: 'cost' | 'customers' | 'billing' = 'cost'
  if (initialSubject === 'managed') historyModule = 'customers'
  if (initialSubject === 'reconciliation') historyModule = 'billing'
  const showReconciliation =
    (isAdmin && !!filters.agent_id) || subject === 'reconciliation'
  const draftRange = getFilterRange(draftFilters)
  const managedUsers = managedUsersQuery.data?.data ?? []
  const subjectOptions = isAdmin
    ? [
        { value: 'all', label: t('All users') },
        ...managedUsers.map(managedCustomerOption),
      ]
    : [
        ...(initialSubject ? [] : [{ value: 'self', label: t('My data') }]),
        ...(initialSubject === 'reconciliation'
          ? []
          : [{ value: 'managed', label: t('All assigned customers') }]),
        ...(userRole === ROLE.AGENT && initialSubject !== 'managed'
          ? [{ value: 'reconciliation', label: t('Platform reconciliation') }]
          : []),
        ...(initialSubject === 'reconciliation' ? [] : managedUsers).map(
          managedCustomerOption
        ),
      ]

  const applyFilters = () => {
    const next = { ...draftFilters }
    for (const key of [
      'model',
      'group',
      'token',
      'channel',
      'username',
      'agent_id',
    ] as const) {
      if (next[key] != null) next[key] = next[key].trim()
    }
    if (isAdmin) {
      for (const key of ['agent_id', 'channel'] as const) {
        const id = next[key]
        if (id && !isValidFilterId(id)) {
          toast.error(
            [
              key === 'agent_id' ? t('Reseller ID') : t('Channel ID'),
              t('Please enter a valid number'),
            ].join(' · ')
          )
          return
        }
      }
    }
    setPage(1)
    setDraftFilters(next)
    setFilters(next)
    setSearchVersion((value) => value + 1)
  }

  const resetFilters = () => {
    const next = defaultFilters()
    setPage(1)
    setDraftFilters(next)
    setFilters(next)
    if (isAdmin || canViewCustomerBills)
      setSubject(isAdmin ? 'all' : (initialSubject ?? 'self'))
    setSearchVersion((value) => value + 1)
  }

  const updateDraft = (
    key: keyof CostStatisticsFilters,
    value: string | CostStatisticsPeriod | CostStatisticsType
  ) => {
    setDraftFilters((current) => ({ ...current, [key]: value }))
  }

  const handlePeriodChange = (period: CostStatisticsPeriod) => {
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

  const activeTypeLabel =
    TYPE_OPTIONS.find((option) => option.value === draftFilters.type)?.label ||
    'All Types'

  return (
    <Main
      className={cn(
        'bg-muted/30 p-3 sm:p-4',
        initialSubject && 'overflow-y-auto'
      )}
    >
      <div
        className={cn(
          'bg-card flex flex-1 flex-col rounded-3xl border p-4 shadow-xs sm:p-6',
          initialSubject ? 'min-h-min' : 'min-h-0'
        )}
      >
        <h1 className='text-2xl font-bold tracking-tight'>
          {t(
            initialSubject === 'reconciliation'
              ? 'Platform reconciliation'
              : initialSubject === 'managed'
                ? 'Customer bills'
                : 'Cost Statistics'
          )}
        </h1>

        <div className='mt-5 rounded-2xl border p-3'>
          <div className='flex flex-col gap-3'>
            <div className='flex flex-col gap-2 lg:flex-row'>
              {(canViewCustomerBills || isAdmin) && (
                <SearchableSubjectSelect
                  value={subject}
                  options={subjectOptions}
                  onValueChange={(value) => {
                    setSubject(value as CostStatisticsSubject)
                    setPage(1)
                  }}
                  ariaLabel={t('View subject')}
                  className='h-9 min-w-0 flex-1 justify-between rounded-full px-3 font-normal lg:max-w-[320px]'
                />
              )}
              <DateRangePicker
                period={draftFilters.period}
                start={draftRange.start}
                end={draftRange.end}
                maxCustomRangeSeconds={
                  isAdmin ? undefined : MAX_NON_ADMIN_CUSTOM_RANGE_SECONDS
                }
                onPeriodChange={handlePeriodChange}
                onRangeChange={handleCustomRangeChange}
              />

              <Select
                items={[
                  { value: 'day', label: t('Daily Query') },
                  { value: 'month', label: t('Monthly Query') },
                ]}
                value={draftFilters.granularity ?? 'day'}
                onValueChange={(value) => {
                  if (value === 'day' || value === 'month')
                    updateDraft('granularity', value)
                }}
              >
                <SelectTrigger className='h-9 flex-1 rounded-full lg:max-w-[370px]'>
                  <SelectValue />
                </SelectTrigger>
                <SelectContent alignItemWithTrigger={false}>
                  <SelectGroup>
                    <SelectItem value='day'>{t('Daily Query')}</SelectItem>
                    <SelectItem value='month'>{t('Monthly Query')}</SelectItem>
                  </SelectGroup>
                </SelectContent>
              </Select>

              <Select
                value={draftFilters.type}
                onValueChange={(value) => {
                  updateDraft('type', (value || 'all') as CostStatisticsType)
                }}
              >
                <SelectTrigger className='h-9 flex-1 rounded-full lg:max-w-[370px]'>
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

              <Button
                type='button'
                variant='ghost'
                className='h-9 rounded-full'
                onClick={() => setExpanded((value) => !value)}
              >
                {t(expanded ? 'Collapse' : 'Expand')}
                <ChevronDown
                  data-icon='inline-end'
                  className={cn(expanded && 'rotate-180')}
                />
              </Button>
            </div>

            {expanded && (
              <CostFilters
                key={subject}
                filters={draftFilters}
                options={isPlaceholderData ? undefined : stats.options}
                rows={isPlaceholderData ? [] : stats.items}
                onChange={updateDraft}
              />
            )}

            <div className='flex flex-col gap-3 lg:flex-row lg:items-end lg:justify-between'>
              <div className='flex min-w-0 flex-col gap-2'>
                <div className='flex flex-wrap items-center gap-2'>
                  <SummaryBadge
                    label={t('Original Price')}
                    value={formatLogQuota(stats.summary.original_quota ?? 0)}
                    loading={loadingContent}
                  />
                  <SummaryBadge
                    label={t(
                      showReconciliation ? 'Customer deduction' : 'Deduction'
                    )}
                    value={formatLogQuota(
                      stats.summary.quota - (stats.summary.agent_own_quota ?? 0)
                    )}
                    loading={loadingContent}
                  />
                  {showReconciliation && (
                    <SummaryBadge
                      label={t('Platform reconciliation total')}
                      value={formatLogQuota(
                        (stats.summary.agent_cost_quota ?? 0) +
                          (stats.summary.agent_own_quota ?? 0)
                      )}
                      loading={loadingContent}
                    />
                  )}
                  {stats.summary.agent_own_quota != null && (
                    <SummaryBadge
                      label={t('Reseller own usage')}
                      value={formatLogQuota(stats.summary.agent_own_quota)}
                      loading={loadingContent}
                    />
                  )}
                  <SummaryBadge
                    label={t('Requests')}
                    value={formatNumber(stats.summary.request_count)}
                    loading={loadingContent}
                  />
                  <DataFreshnessIndicator updatedAt={dataUpdatedAt} />
                </div>
              </div>

              <div className='flex flex-wrap justify-start gap-2 lg:justify-end'>
                <ExportActions
                  module={historyModule}
                  disabled={isFetching || isPlaceholderData}
                  generate={(record) =>
                    costExport(
                      {
                        stats,
                        filters,
                        isAdmin,
                        isAgent: userRole === ROLE.AGENT,
                        subject,
                        showReconciliation,
                        subjectLabel: canViewCustomerBills
                          ? subjectOptions.find(
                              (option) => option.value === subject
                            )?.label
                          : undefined,
                      },
                      record
                    )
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

        <div
          className={cn(
            'mt-4 min-w-0 flex-1 overflow-auto rounded-2xl border',
            initialSubject ? 'min-h-24 [contain:size]' : 'min-h-0'
          )}
        >
          <CostStatisticsTable
            data={stats.items}
            loading={loadingContent}
            columnVisibility={columnVisibility}
            showUserColumn={
              (canViewCustomerBills && subject !== 'self') ||
              (isAdmin && !!filters.agent_id)
            }
            showAgentCost={isAdmin || subject === 'reconciliation'}
          />
        </div>

        <div className='mt-3 shrink-0'>
          <PaginationControls
            page={page}
            pageSize={stats.page_size || DEFAULT_PAGE_SIZE}
            total={stats.total}
            onPageChange={setPage}
          />
        </div>
      </div>
    </Main>
  )
}
