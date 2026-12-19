import { ArrowDown, ArrowUp, Copy, Pencil } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { copyToClipboard } from '@/lib/copy-to-clipboard'
import { formatLogQuota, formatQuota } from '@/lib/format'
import { ROLE } from '@/lib/roles'
import { cn } from '@/lib/utils'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Empty, EmptyHeader, EmptyTitle } from '@/components/ui/empty'
import { StaticDataTable } from '@/components/data-table/static/static-data-table'
import type { BalanceFilter, BalanceRow } from './api'
import { formatThreshold } from './threshold'

export function BalanceTable({
  items,
  onThreshold,
  limit,
  updatedAt,
  busy,
  states,
  types,
  order,
  toggleSort,
  currency,
}: {
  items: BalanceRow[]
  onThreshold: (row: BalanceRow) => void
  limit: number
  updatedAt: number
  busy: boolean
  states: Record<BalanceFilter, { label: string }>
  types: Record<'agent' | 'agent_customer' | 'direct', string>
  order: 'asc' | 'desc'
  toggleSort: () => void
  currency: string
}) {
  const { t } = useTranslation()
  const SortIcon = order === 'asc' ? ArrowUp : ArrowDown
  const typeLabel = (row: BalanceRow) =>
    row.role === ROLE.AGENT
      ? types.agent
      : row.agent_name
        ? types.agent_customer
        : types.direct
  const accountLabel = (row: BalanceRow) => {
    if (row.role === ROLE.AGENT) return row.username
    const name = row.display_name || row.username
    return row.agent_name ? `${name}（${row.agent_name}）` : name
  }
  const thresholdButton = (row: BalanceRow) => (
    <Button
      variant='ghost'
      size='xs'
      className='h-auto max-w-full flex-wrap py-1'
      disabled={busy}
      aria-label={`${t('Set customer threshold')} · ${row.username}`}
      title={t('Set customer threshold')}
      onClick={() => onThreshold(row)}
    >
      <span
        className={cn(
          'break-all whitespace-normal tabular-nums',
          row.custom_threshold == null && 'text-muted-foreground'
        )}
      >
        {formatThreshold(row.custom_threshold ?? limit)}
      </span>
      <Pencil aria-hidden='true' data-icon='inline-end' />
    </Button>
  )
  const copy = async (row: BalanceRow) => {
    const label = accountLabel(row)
    const message = [
      `${typeLabel(row)}: ${label === row.username ? label : `${label} · ${row.username}`}`,
      `${t('Wallet balance')} (${currency}): ${formatQuota(row.quota)}`,
      `${t('Status')}: ${row.status === 1 ? t('Enabled') : t('Disabled')}`,
      new Date(updatedAt).toLocaleString(),
    ].join('\n')
    if (await copyToClipboard(message)) toast.success(t('Copied'))
    else toast.error(t('Copy failed'))
  }

  return (
    <StaticDataTable
      className='min-h-56 flex-1 [scrollbar-gutter:stable] overflow-auto rounded-xl [&>[data-slot=table-container]]:overflow-visible'
      tableClassName='table-fixed [&_thead]:bg-muted [&_thead]:sticky [&_thead]:top-0 [&_thead]:z-10'
      containerProps={{ 'aria-busy': busy }}
      data={items}
      getRowKey={(row) => row.username}
      columns={[
        {
          id: 'name',
          header: t('Customer'),
          cell: (row) => {
            const label = accountLabel(row)
            return (
              <div className='grid min-w-0 gap-1 break-all whitespace-normal'>
                <span className='font-medium'>{label}</span>
                {label !== row.username && (
                  <span className='text-muted-foreground text-xs'>
                    {row.username}
                  </span>
                )}
                <span className='text-muted-foreground text-xs md:hidden'>
                  {typeLabel(row)}
                  {row.status !== 1 && ` · ${t('Disabled')}`}
                </span>
              </div>
            )
          },
        },
        {
          id: 'type',
          header: t('Type'),
          className: 'hidden w-[14%] md:table-cell',
          cellClassName: 'hidden md:table-cell',
          cell: (row) => typeLabel(row),
        },
        {
          id: 'status',
          header: t('Status'),
          className: 'hidden w-[12%] md:table-cell',
          cellClassName: 'hidden md:table-cell',
          cell: (row) => (
            <Badge variant={row.status === 1 ? 'outline' : 'destructive'}>
              {row.status === 1 ? t('Enabled') : t('Disabled')}
            </Badge>
          ),
        },
        {
          id: 'balance',
          header: (
            <Button
              variant='ghost'
              size='sm'
              className='max-w-full'
              title={
                order === 'asc'
                  ? t('Lowest balance first')
                  : t('Highest balance first')
              }
              onClick={toggleSort}
            >
              <span className='truncate'>
                {t('Wallet balance')} ({currency})
              </span>
              <SortIcon data-icon='inline-end' />
            </Button>
          ),
          className: 'w-[44%] px-0 text-right md:w-[24%] lg:w-[20%]',
          cellClassName: 'text-right',
          cell: (row) => {
            const state =
              row.quota <= 0
                ? 'exhausted'
                : row.quota <= (row.custom_threshold ?? limit)
                  ? 'low'
                  : 'healthy'
            return (
              <div className='flex flex-col items-end gap-1'>
                <span
                  className={cn(
                    'font-semibold break-all whitespace-normal tabular-nums',
                    state === 'exhausted' && 'text-destructive'
                  )}
                  title={formatLogQuota(row.quota)}
                >
                  {formatQuota(row.quota)}
                </span>
                <span className='text-muted-foreground inline-flex items-center gap-1.5 text-xs whitespace-normal'>
                  <span
                    className={cn(
                      'size-1.5 shrink-0 rounded-full',
                      state === 'exhausted'
                        ? 'bg-destructive'
                        : state === 'low'
                          ? 'bg-warning'
                          : 'bg-success'
                    )}
                  />
                  {states[state].label}
                </span>
                <div className='flex flex-wrap items-center justify-end text-xs lg:hidden'>
                  <span className='text-muted-foreground'>
                    {row.custom_threshold == null
                      ? t('Default threshold')
                      : t('Custom threshold')}
                  </span>
                  {thresholdButton(row)}
                </div>
              </div>
            )
          },
        },
        {
          id: 'threshold',
          header: t('Low balance threshold'),
          className: 'hidden w-[18%] text-right lg:table-cell',
          cellClassName: 'hidden lg:table-cell',
          cell: (row) => (
            <div className='flex flex-col items-end'>
              {thresholdButton(row)}
              {row.custom_threshold != null && (
                <span className='text-info pe-2 text-xs'>
                  {t('Customized')}
                </span>
              )}
            </div>
          ),
        },
        {
          id: 'copy',
          header: t('Operation'),
          className: 'w-14 text-right md:w-40',
          cellClassName: 'text-right',
          cell: (row) => (
            <Button
              variant='ghost'
              size='sm'
              aria-label={`${t('Copy follow-up details')} · ${row.username}`}
              title={t('Copy follow-up details')}
              disabled={busy}
              onClick={() => void copy(row)}
            >
              <Copy data-icon='inline-start' />
              <span className='hidden md:inline'>
                {t('Copy follow-up details')}
              </span>
            </Button>
          ),
        },
      ]}
      emptyContent={
        <Empty>
          <EmptyHeader>
            <EmptyTitle>{t('No results found.')}</EmptyTitle>
          </EmptyHeader>
        </Empty>
      }
    />
  )
}
