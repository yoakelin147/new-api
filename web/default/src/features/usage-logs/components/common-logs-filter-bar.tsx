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
import { useState, useEffect, useCallback, useMemo } from 'react'
import { useQuery, useQueryClient, useIsFetching } from '@tanstack/react-query'
import { useNavigate, getRouteApi } from '@tanstack/react-router'
import { type Table } from '@tanstack/react-table'
import { Download, Eye, EyeOff, Loader2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { useAuthStore } from '@/stores/auth-store'
import { formatLogQuota } from '@/lib/format'
import { ROLE } from '@/lib/roles'
import { useIsAdmin } from '@/hooks/use-admin'
import { Button } from '@/components/ui/button'
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from '@/components/ui/tooltip'
import { SearchableSubjectSelect } from '@/components/searchable-subject-select'
import { exportAllLogs, getManagedLogUsers } from '../api'
import {
  LOG_TYPE_ALL_VALUE,
  LOG_TYPE_FILTERS,
  STREAM_STATUS_FILTERS,
} from '../constants'
import { buildUsageLogsXlsx, downloadUsageLogsXlsx } from '../lib/export-xlsx'
import { buildSearchParams } from '../lib/filter'
import { buildApiParams, getDefaultTimeRange } from '../lib/utils'
import type { CommonLogFilters, StreamStatusFilter } from '../types'
import { CommonLogsStats } from './common-logs-stats'
import { CompactDateTimeRangePicker } from './compact-date-time-range-picker'
import {
  LogsFilterField,
  LogsFilterInput,
  LogsFilterToolbar,
} from './logs-filter-toolbar'
import { useUsageLogsContext } from './usage-logs-provider'

const route = getRouteApi('/_authenticated/usage-logs/$section')
const logTypeValues = ['0', '1', '2', '3', '4', '5', '6'] as const
const streamStatusValues = [
  'all',
  'error',
  'client_gone',
  'timeout',
  'scanner_error',
  'handler_stop',
  'panic',
  'ping_fail',
] as const

type LogTypeValue = (typeof logTypeValues)[number]

function isLogTypeValue(value: string): value is LogTypeValue {
  return (logTypeValues as readonly string[]).includes(value)
}

type StreamStatusValue = (typeof streamStatusValues)[number]

function isStreamStatusValue(value: string): value is StreamStatusValue {
  return (streamStatusValues as readonly string[]).includes(value)
}

interface CommonLogsFilterBarProps<TData> {
  table: Table<TData>
}

export function CommonLogsFilterBar<TData>(
  props: CommonLogsFilterBarProps<TData>
) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const searchParams = route.useSearch()
  const isAdmin = useIsAdmin()
  const userRole = useAuthStore((state) => state.auth.user?.role)
  const isSales = userRole === ROLE.SALES
  const { sensitiveVisible, setSensitiveVisible, logSubject, setLogSubject } =
    useUsageLogsContext()
  const managedUsersQuery = useQuery({
    queryKey: ['managed-log-users'],
    queryFn: getManagedLogUsers,
    enabled: isSales,
    refetchOnReconnect: false,
    refetchOnWindowFocus: false,
  })
  const fetchingLogs = useIsFetching({ queryKey: ['logs'] })

  const [filters, setFilters] = useState<CommonLogFilters>(() => {
    const { start, end } = getDefaultTimeRange()
    return { startTime: start, endTime: end }
  })
  const [logType, setLogType] = useState<LogTypeValue>(LOG_TYPE_ALL_VALUE)
  const [streamStatus, setStreamStatus] = useState<StreamStatusValue>('all')
  const [exporting, setExporting] = useState(false)

  useEffect(() => {
    const { start, end } = getDefaultTimeRange()
    // Route navigation is the source of truth for the applied filter state.
    // eslint-disable-next-line react-hooks/set-state-in-effect
    setFilters({
      startTime: searchParams.startTime
        ? new Date(searchParams.startTime)
        : start,
      endTime: searchParams.endTime ? new Date(searchParams.endTime) : end,
      channel: searchParams.channel || undefined,
      model: searchParams.model || undefined,
      token: searchParams.token || undefined,
      group: searchParams.group || undefined,
      username: searchParams.username || undefined,
      requestId: searchParams.requestId || undefined,
      upstreamRequestId: searchParams.upstreamRequestId || undefined,
    })

    const typeArr = searchParams.type
    const nextLogType =
      Array.isArray(typeArr) &&
      typeArr.length === 1 &&
      isLogTypeValue(typeArr[0])
        ? typeArr[0]
        : LOG_TYPE_ALL_VALUE
    setLogType(nextLogType)
    setStreamStatus(searchParams.streamStatus || 'all')
  }, [
    searchParams.startTime,
    searchParams.endTime,
    searchParams.channel,
    searchParams.model,
    searchParams.token,
    searchParams.group,
    searchParams.username,
    searchParams.requestId,
    searchParams.upstreamRequestId,
    searchParams.streamStatus,
    searchParams.type,
  ])

  const handleChange = useCallback(
    (field: keyof CommonLogFilters, value: Date | string | undefined) => {
      setFilters((prev) => ({ ...prev, [field]: value }))
    },
    []
  )

  const handleApply = useCallback(() => {
    const filterParams = buildSearchParams(filters, 'common')
    navigate({
      to: '/usage-logs/$section',
      params: { section: 'common' },
      search: {
        ...filterParams,
        type: [logType],
        ...(streamStatus !== 'all'
          ? { streamStatus: streamStatus as StreamStatusFilter }
          : {}),
        page: 1,
      },
    })
    queryClient.invalidateQueries({ queryKey: ['logs'] })
    queryClient.invalidateQueries({ queryKey: ['usage-logs-stats'] })
  }, [filters, logType, navigate, queryClient, streamStatus])

  const handleReset = useCallback(() => {
    const { start, end } = getDefaultTimeRange()
    const resetFilters: CommonLogFilters = { startTime: start, endTime: end }
    setFilters(resetFilters)
    setLogType(LOG_TYPE_ALL_VALUE)
    setStreamStatus('all')

    navigate({
      to: '/usage-logs/$section',
      params: { section: 'common' },
      search: {
        page: 1,
        type: [LOG_TYPE_ALL_VALUE],
        startTime: start.getTime(),
        endTime: end.getTime(),
      },
    })
    queryClient.invalidateQueries({ queryKey: ['logs'] })
    queryClient.invalidateQueries({ queryKey: ['usage-logs-stats'] })
  }, [navigate, queryClient])

  const handleKeyDown = useCallback(
    (e: React.KeyboardEvent) => {
      if (e.key === 'Enter') handleApply()
    },
    [handleApply]
  )

  const handleExport = useCallback(async () => {
    setExporting(true)
    try {
      const result = await exportAllLogs(
        buildApiParams({
          page: 1,
          pageSize: 1,
          searchParams,
          isAdmin: true,
          usernameOverride:
            logSubject === 'self'
              ? useAuthStore.getState().auth.user?.username
              : undefined,
        })
      )
      const logs = result.data || []
      if (!result.success) {
        toast.error(result.message || t('Failed to export logs'))
        return
      }
      if (logs.length === 0) {
        toast.warning(t('No data to export'))
        return
      }
      downloadUsageLogsXlsx(buildUsageLogsXlsx(logs, formatLogQuota))
      toast.success(t('Export completed'))
    } catch {
      toast.error(t('Failed to export logs'))
    } finally {
      setExporting(false)
    }
  }, [logSubject, searchParams, t])

  const hasExpandedFilters =
    !!filters.token ||
    !!filters.username ||
    !!filters.channel ||
    !!filters.requestId ||
    !!filters.upstreamRequestId

  const hasTypeFilter = logType !== LOG_TYPE_ALL_VALUE
  const hasStreamStatusFilter = streamStatus !== 'all'
  const hasAdditionalFilters =
    !!filters.model ||
    !!filters.group ||
    hasTypeFilter ||
    hasStreamStatusFilter ||
    hasExpandedFilters

  const expandedFilterCount = [
    filters.token,
    isAdmin ? filters.username : undefined,
    isAdmin ? filters.channel : undefined,
    filters.requestId,
    filters.upstreamRequestId,
  ].filter(Boolean).length
  const sensitiveType = sensitiveVisible ? 'text' : 'password'
  const logTypeItems = useMemo(
    () =>
      LOG_TYPE_FILTERS.map((type) => ({
        value: type.value,
        label: t(type.label),
      })),
    [t]
  )
  const logTypeLabel =
    logTypeItems.find((type) => type.value === logType)?.label ?? t('All Types')
  const streamStatusItems = useMemo(
    () =>
      STREAM_STATUS_FILTERS.map((status) => ({
        value: status.value,
        label: t(status.label),
      })),
    [t]
  )
  const streamStatusLabel =
    streamStatusItems.find((status) => status.value === streamStatus)?.label ??
    t('All Stream Statuses')
  const managedUsers = managedUsersQuery.data?.data ?? []
  const subjectItems = isAdmin
    ? [
        { value: 'all', label: t('All users') },
        { value: 'self', label: t('My logs') },
      ]
    : [
        { value: 'self', label: t('My logs') },
        { value: 'managed', label: t('All assigned customers') },
        ...managedUsers.map((user) => ({
          value: `customer:${user.id}`,
          label: user.display_name
            ? `${user.username} (${user.display_name})`
            : user.username,
          keywords: `${user.username} ${user.display_name ?? ''} ${user.id}`,
        })),
      ]
  const subjectLabel =
    subjectItems.find((item) => item.value === logSubject)?.label ??
    t('View subject')
  const handleSubjectChange = (value: string) => {
    setLogSubject(value as typeof logSubject)
    props.table.setPageIndex(0)
    queryClient.invalidateQueries({ queryKey: ['logs'] })
    queryClient.invalidateQueries({ queryKey: ['usage-logs-stats'] })
  }
  const subjectFilter = (isAdmin || isSales) && (
    <LogsFilterField>
      {isSales ? (
        <SearchableSubjectSelect
          value={logSubject}
          options={subjectItems}
          onValueChange={handleSubjectChange}
          ariaLabel={t('View subject')}
          className='h-9 w-full justify-between px-3 font-normal'
        />
      ) : (
        <Select
          items={subjectItems}
          value={logSubject}
          onValueChange={(value) =>
            value !== null && handleSubjectChange(value)
          }
        >
          <SelectTrigger aria-label={t('View subject')}>
            <SelectValue>{subjectLabel}</SelectValue>
          </SelectTrigger>
          <SelectContent alignItemWithTrigger={false}>
            <SelectGroup>
              {subjectItems.map((item) => (
                <SelectItem key={item.value} value={item.value}>
                  {item.label}
                </SelectItem>
              ))}
            </SelectGroup>
          </SelectContent>
        </Select>
      )}
    </LogsFilterField>
  )

  const statsBar = (
    <div className='flex flex-wrap items-center gap-2'>
      <CommonLogsStats />
      <Tooltip>
        <TooltipTrigger
          render={
            <Button
              variant='ghost'
              size='icon'
              onClick={() => setSensitiveVisible(!sensitiveVisible)}
              aria-label={sensitiveVisible ? t('Hide') : t('Show')}
              className='text-muted-foreground hover:text-foreground size-7'
            />
          }
        >
          {sensitiveVisible ? <Eye /> : <EyeOff />}
        </TooltipTrigger>
        <TooltipContent>
          {sensitiveVisible ? t('Hide') : t('Show')}
        </TooltipContent>
      </Tooltip>
    </div>
  )

  const dateRangeFilter = (
    <LogsFilterField wide>
      <CompactDateTimeRangePicker
        start={filters.startTime}
        end={filters.endTime}
        onChange={({ start, end }) => {
          handleChange('startTime', start)
          handleChange('endTime', end)
        }}
      />
    </LogsFilterField>
  )
  const modelFilter = (
    <LogsFilterField>
      <LogsFilterInput
        placeholder={t('Model Name')}
        value={filters.model || ''}
        onChange={(e) => handleChange('model', e.target.value)}
        onKeyDown={handleKeyDown}
      />
    </LogsFilterField>
  )
  const groupFilter = (
    <LogsFilterField>
      <LogsFilterInput
        placeholder={t('Group')}
        type={sensitiveType}
        value={filters.group || ''}
        onChange={(e) => handleChange('group', e.target.value)}
        onKeyDown={handleKeyDown}
      />
    </LogsFilterField>
  )
  const typeFilter = (
    <LogsFilterField>
      <Select
        items={logTypeItems}
        value={logType}
        onValueChange={(value) => {
          setLogType(
            value !== null && isLogTypeValue(value) ? value : LOG_TYPE_ALL_VALUE
          )
        }}
      >
        <SelectTrigger>
          <SelectValue>{logTypeLabel}</SelectValue>
        </SelectTrigger>
        <SelectContent alignItemWithTrigger={false}>
          <SelectGroup>
            {LOG_TYPE_FILTERS.map((type) => (
              <SelectItem key={type.value} value={type.value}>
                {t(type.label)}
              </SelectItem>
            ))}
          </SelectGroup>
        </SelectContent>
      </Select>
    </LogsFilterField>
  )
  const streamStatusFilter = isAdmin && (
    <LogsFilterField>
      <Select
        items={streamStatusItems}
        value={streamStatus}
        onValueChange={(value) => {
          if (value !== null && isStreamStatusValue(value)) {
            setStreamStatus(value)
          }
        }}
      >
        <SelectTrigger aria-label={t('Stream Status Filter')}>
          <SelectValue>{streamStatusLabel}</SelectValue>
        </SelectTrigger>
        <SelectContent alignItemWithTrigger={false}>
          <SelectGroup>
            {streamStatusItems.map((status) => (
              <SelectItem key={status.value} value={status.value}>
                {status.label}
              </SelectItem>
            ))}
          </SelectGroup>
        </SelectContent>
      </Select>
    </LogsFilterField>
  )
  const advancedFilters = (
    <>
      <LogsFilterField>
        <LogsFilterInput
          placeholder={t('Token Name')}
          type={sensitiveType}
          value={filters.token || ''}
          onChange={(e) => handleChange('token', e.target.value)}
          onKeyDown={handleKeyDown}
        />
      </LogsFilterField>
      {isAdmin && (
        <LogsFilterField>
          <LogsFilterInput
            placeholder={t('Username')}
            type={sensitiveType}
            value={filters.username || ''}
            onChange={(e) => handleChange('username', e.target.value)}
            onKeyDown={handleKeyDown}
          />
        </LogsFilterField>
      )}
      {isAdmin && (
        <LogsFilterField>
          <LogsFilterInput
            placeholder={t('Channel ID')}
            value={filters.channel || ''}
            onChange={(e) => handleChange('channel', e.target.value)}
            onKeyDown={handleKeyDown}
          />
        </LogsFilterField>
      )}
      <LogsFilterField>
        <LogsFilterInput
          placeholder={t('Request ID')}
          value={filters.requestId || ''}
          onChange={(e) => handleChange('requestId', e.target.value)}
          onKeyDown={handleKeyDown}
        />
      </LogsFilterField>
      {isAdmin && (
        <LogsFilterField>
          <LogsFilterInput
            placeholder={t('Upstream Request ID')}
            value={filters.upstreamRequestId || ''}
            onChange={(e) => handleChange('upstreamRequestId', e.target.value)}
            onKeyDown={handleKeyDown}
          />
        </LogsFilterField>
      )}
    </>
  )

  return (
    <LogsFilterToolbar
      table={props.table}
      stats={statsBar}
      actions={
        isAdmin ? (
          <Button
            type='button'
            variant='outline'
            onClick={handleExport}
            disabled={exporting}
          >
            {exporting ? (
              <Loader2 data-icon='inline-start' className='animate-spin' />
            ) : (
              <Download data-icon='inline-start' />
            )}
            {t('Export XLSX')}
          </Button>
        ) : null
      }
      primaryFilters={
        <>
          {subjectFilter}
          {dateRangeFilter}
          {modelFilter}
          {groupFilter}
          {typeFilter}
          {streamStatusFilter}
        </>
      }
      advancedFilters={advancedFilters}
      mobilePinnedFilters={
        <>
          {subjectFilter}
          {dateRangeFilter}
        </>
      }
      mobileFilters={
        <>
          {modelFilter}
          {groupFilter}
          {typeFilter}
          {streamStatusFilter}
          {advancedFilters}
        </>
      }
      mobileFilterCount={
        [
          filters.model,
          filters.group,
          hasTypeFilter,
          hasStreamStatusFilter,
        ].filter(Boolean).length + expandedFilterCount
      }
      hasAdvancedActiveFilters={hasExpandedFilters}
      advancedFilterCount={expandedFilterCount}
      hasActiveFilters={hasAdditionalFilters}
      onSearch={handleApply}
      searchLoading={fetchingLogs > 0}
      onReset={handleReset}
    />
  )
}
