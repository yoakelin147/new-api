import { useState } from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import {
  CircleAlert,
  CircleCheck,
  Pencil,
  RefreshCw,
  RotateCcw,
  Search,
  Users,
  Wallet,
  X,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { useAuthStore } from '@/stores/auth-store'
import { useSystemConfigStore } from '@/stores/system-config-store'
import { getCurrencyLabel } from '@/lib/currency'
import { formatNumber } from '@/lib/format'
import { ROLE } from '@/lib/roles'
import { cn } from '@/lib/utils'
import { useDebounce } from '@/hooks/use-debounce'
import { Button } from '@/components/ui/button'
import { Empty, EmptyHeader, EmptyTitle } from '@/components/ui/empty'
import {
  InputGroup,
  InputGroupAddon,
  InputGroupButton,
  InputGroupInput,
} from '@/components/ui/input-group'
import { Skeleton } from '@/components/ui/skeleton'
import { DataFreshnessIndicator } from '@/components/data-freshness-indicator'
import { PageFooterPortal, SectionPageLayout } from '@/components/layout'
import {
  OverviewPagination,
  overviewSelectClass,
} from '@/features/model-overview/pagination'
import { fetchBalances, type BalanceFilter, type BalanceRow } from './api'
import { BalanceTable } from './balance-table'
import { formatThreshold } from './threshold'
import { ThresholdDialog, type ThresholdTarget } from './threshold-dialog'

export function CustomerBalances() {
  const user = useAuthStore((state) => state.auth.user)
  const currency = useSystemConfigStore((state) => state.config.currency)
  const loading = useSystemConfigStore((state) => state.loading)
  if (user?.role !== ROLE.SALES) return null
  if (loading) return <Skeleton className='m-4 h-32' />
  // Close any unsaved editor when the unit changes. Saved thresholds are in quota units.
  const scope = [
    user.id,
    currency.quotaDisplayType,
    currency.quotaPerUnit,
    currency.usdExchangeRate,
    currency.customCurrencySymbol,
    currency.customCurrencyExchangeRate,
  ].join(':')
  return (
    <SalesWalletList key={scope} viewer={user.id} unit={getCurrencyLabel()} />
  )
}

function SalesWalletList({ viewer, unit }: { viewer: number; unit: string }) {
  const client = useQueryClient()
  const { t } = useTranslation()
  const [draft, setDraft] = useState('')
  const keyword = useDebounce(draft.trim(), 300)
  const [target, setTarget] = useState<ThresholdTarget | null>(null)
  const [kind, setKind] = useState('all')
  const [balance, setBalance] = useState<BalanceFilter>('all')
  const [order, setOrder] = useState<'asc' | 'desc'>('asc')
  const [page, setPage] = useState(1)
  const [size, setSize] = useState(20)
  const pending = keyword !== draft.trim()
  const params = {
    p: page,
    page_size: size,
    keyword,
    kind,
    balance,
    order,
  }
  const query = useQuery({
    queryKey: ['customer-balances', viewer, params],
    queryFn: ({ signal }) => fetchBalances(params, signal),
    enabled: !pending,
    gcTime: 0,
    refetchInterval: 60_000,
    retry: false,
  })
  const busy = pending || query.isFetching
  const data = query.isError ? undefined : query.data
  const limit = data?.threshold ?? 0
  const states = {
    all: {
      label: t('All assigned customers'),
      icon: Users,
      color: 'text-info bg-info/10',
    },
    exhausted: {
      label: t('Balance depleted'),
      icon: CircleAlert,
      color: 'text-destructive bg-destructive/10',
    },
    low: {
      label: t('Low balance'),
      icon: Wallet,
      color: 'text-warning bg-warning/10',
    },
    healthy: {
      label: t('Healthy balance'),
      icon: CircleCheck,
      color: 'text-success bg-success/10',
    },
  }
  const types = {
    direct: t('Direct customer'),
    agent: t('Reseller'),
    agent_customer: t('Reseller customer'),
  }
  const openThreshold = (row?: BalanceRow) => {
    if (!data) return
    setTarget(
      row
        ? { row, saved: row.custom_threshold, inherited: data.threshold }
        : { saved: data.sales_threshold, inherited: data.platform_threshold }
    )
  }
  const changeDraft = (next: string) => {
    setDraft(next)
    setPage(1)
  }
  const toggleSort = () => {
    setOrder(order === 'asc' ? 'desc' : 'asc')
    setPage(1)
  }
  const searchLabel = t('Search username, display name or reseller')
  return (
    <SectionPageLayout>
      <SectionPageLayout.Title>{t('Customer balance')}</SectionPageLayout.Title>
      <SectionPageLayout.Actions>
        <DataFreshnessIndicator
          className='hidden sm:flex'
          updatedAt={data && query.dataUpdatedAt}
        />
        <Button
          variant='outline'
          disabled={busy}
          onClick={() => {
            void client.invalidateQueries({ queryKey: ['status'], exact: true })
            void query.refetch()
          }}
        >
          <RefreshCw
            data-icon='inline-start'
            className={cn(query.isFetching && 'motion-safe:animate-spin')}
          />
          {t('Refresh')}
        </Button>
      </SectionPageLayout.Actions>
      <SectionPageLayout.Content>
        <div className='flex min-h-full min-w-0 flex-col gap-3 md:h-full'>
          <div className='grid shrink-0 grid-cols-2 gap-2 sm:grid-cols-4 sm:gap-3'>
            {(Object.keys(states) as BalanceFilter[]).map((key) => {
              const { label, icon: Icon, color } = states[key]
              return (
                <Button
                  key={key}
                  variant='outline'
                  aria-pressed={balance === key}
                  onClick={() => {
                    setBalance(key)
                    setPage(1)
                  }}
                  className='aria-pressed:border-primary aria-pressed:bg-muted/60 h-auto min-w-0 justify-start gap-2 rounded-xl p-3 text-start whitespace-normal sm:gap-3 sm:p-4'
                >
                  <span
                    className={cn(
                      'grid size-8 shrink-0 place-items-center rounded-xl sm:size-10',
                      color
                    )}
                  >
                    <Icon aria-hidden='true' className='size-5' />
                  </span>
                  <span className='grid min-w-0 gap-0.5'>
                    <span className='text-muted-foreground text-xs'>
                      {label}
                    </span>
                    <span className='text-xl font-semibold tabular-nums'>
                      {data ? formatNumber(data.counts[key]) : '—'}
                    </span>
                  </span>
                </Button>
              )
            })}
          </div>
          <div className='flex shrink-0 flex-wrap items-center gap-2'>
            <InputGroup className='w-full sm:min-w-60 sm:flex-1'>
              <InputGroupAddon>
                <Search aria-hidden='true' />
              </InputGroupAddon>
              <InputGroupInput
                value={draft}
                maxLength={64}
                aria-label={searchLabel}
                placeholder={searchLabel}
                autoComplete='off'
                onChange={(e) => changeDraft(e.target.value)}
              />
              {draft && (
                <InputGroupAddon align='inline-end'>
                  <InputGroupButton
                    size='icon-xs'
                    aria-label={t('Clear search')}
                    onClick={() => changeDraft('')}
                  >
                    <X aria-hidden='true' />
                  </InputGroupButton>
                </InputGroupAddon>
              )}
            </InputGroup>
            <select
              className={overviewSelectClass}
              aria-label={t('Type')}
              value={kind}
              onChange={(e) => {
                setKind(e.target.value)
                setPage(1)
              }}
            >
              <option value='all'>{t('All Types')}</option>
              {Object.entries(types).map(([key, label]) => (
                <option key={key} value={key}>
                  {label}
                </option>
              ))}
            </select>
            <Button
              variant='outline'
              disabled={busy || !data}
              onClick={() => openThreshold()}
            >
              {t('Default threshold')} · {data ? formatThreshold(limit) : '—'}
              <Pencil data-icon='inline-end' aria-hidden='true' />
            </Button>
            <Button
              variant='outline'
              onClick={() => {
                changeDraft('')
                setKind('all')
                setBalance('all')
                setOrder('asc')
              }}
            >
              <RotateCcw data-icon='inline-start' />
              {t('Reset')}
            </Button>
          </div>
          <p className='text-muted-foreground text-xs leading-relaxed'>
            {t(
              'Wallet balances exclude subscriptions. Individual thresholds override your default.'
            )}
          </p>
          {query.isError ? (
            <Empty>
              <EmptyHeader>
                <EmptyTitle>{t('Failed to load data')}</EmptyTitle>
              </EmptyHeader>
              <Button variant='outline' onClick={() => void query.refetch()}>
                {t('Retry')}
              </Button>
            </Empty>
          ) : !data ? (
            <div
              className='grid gap-2'
              role='status'
              aria-label={t('Loading...')}
            >
              {Array.from({ length: 6 }, (_, i) => (
                <Skeleton className='h-12' key={i} />
              ))}
            </div>
          ) : (
            <BalanceTable
              key={`${data.page}:${size}:${kind}:${balance}:${order}:${keyword}:${limit}`}
              items={data.items}
              onThreshold={openThreshold}
              limit={limit}
              updatedAt={query.dataUpdatedAt}
              busy={busy}
              states={states}
              types={types}
              order={order}
              toggleSort={toggleSort}
              currency={unit}
            />
          )}
          {target && (
            <ThresholdDialog
              unit={unit}
              target={target}
              onClose={() => setTarget(null)}
              onSaved={async () => {
                setTarget(null)
                await client.invalidateQueries({
                  queryKey: ['customer-balances', viewer],
                })
              }}
            />
          )}
          {data && (
            <PageFooterPortal>
              <div className='[&_nav]:border-0 [&_nav]:p-0'>
                <OverviewPagination
                  result={data}
                  updating={busy}
                  onPage={setPage}
                  onPageSize={(value) => {
                    setSize(value)
                    setPage(1)
                  }}
                />
              </div>
            </PageFooterPortal>
          )}
        </div>
      </SectionPageLayout.Content>
    </SectionPageLayout>
  )
}
