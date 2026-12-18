import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { ArrowDownLeft, ArrowUpRight, ChevronDown, Wallet } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { useAuthStore } from '@/stores/auth-store'
import { api } from '@/lib/api'
import { formatLogQuota } from '@/lib/format'
import { isAdminRole } from '@/lib/roles'
import { dateToUnixTimestamp } from '@/lib/time'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { Label } from '@/components/ui/label'
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from '@/components/ui/popover'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { CompactDateTimeRangePicker } from '@/components/compact-date-time-range-picker'
import { CostFilterInput } from '@/features/cost-statistics/cost-filters'
import { isValidFilterId } from '@/features/cost-statistics/lib/filter-id'
import { AgentPage } from './agent-page'

type CreditRow = {
  id: number
  agent_id?: number
  is_customer_transfer?: boolean
  agent_name: string
  customer_id?: number
  customer_name: string
  operator_name: string
  operator_id?: number
  amount: number
  agent_quota: number
  customer_quota: number
  request_key: string
  created_at: number
}

type CreditPage = {
  items: CreditRow[]
  total: number
  summary: { inflow: number; outflow: number; net_quota: number }
}

function signedQuota(amount: number) {
  return `${amount > 0 ? '+' : amount < 0 ? '−' : ''}${formatLogQuota(Math.abs(amount))}`
}

export function CreditLedger({ initialAgentId }: { initialAgentId?: number }) {
  const { t } = useTranslation()
  const user = useAuthStore((state) => state.auth.user)
  const admin = isAdminRole(user?.role)
  const initial: { start?: Date; end?: Date; kind: string; agent: string } = {
    kind: '',
    agent: admin && initialAgentId ? String(initialAgentId) : '',
  }
  const [draft, setDraft] = useState(initial)
  const [filter, setFilter] = useState(initial)
  const [page, setPage] = useState(1)
  const credits = useQuery({
    queryKey: [
      'reseller',
      user?.id,
      user?.role,
      'credits',
      admin,
      filter,
      page,
      t,
    ],
    queryFn: async ({ signal }) => {
      const params = new URLSearchParams({
        p: String(page),
        page_size: '20',
        kind: filter.kind,
      })
      if (filter.start)
        params.set('start_timestamp', String(dateToUnixTimestamp(filter.start)))
      if (filter.end)
        params.set('end_timestamp', String(dateToUnixTimestamp(filter.end)))
      if (admin && filter.agent) params.set('agent_id', filter.agent)
      const result = await api.get<{
        success: boolean
        data: CreditPage
        message?: string
      }>(`${admin ? '/api/admin/agents' : '/api/agents'}/transfers?${params}`, {
        signal,
        skipBusinessError: true,
      })
      if (!result.data.success)
        throw new Error(
          result.data.message || t('Failed to load credit ledger')
        )
      return result.data.data
    },
  })
  const totals = credits.data?.summary
  const pageCount = Math.max(1, Math.ceil((credits.data?.total ?? 0) / 20))
  return (
    <AgentPage>
      <header className='border-border/70 bg-muted/25 flex items-center gap-3 rounded-2xl border px-4 py-3 sm:px-5'>
        <span className='bg-background ring-border flex size-10 shrink-0 items-center justify-center rounded-xl ring-1'>
          <Wallet className='size-5' aria-hidden='true' />
        </span>
        <div>
          <h1
            id='agent-page-title'
            className='text-2xl font-semibold tracking-tight'
          >
            {t('Credit ledger')}
          </h1>
          <p className='text-muted-foreground mt-1 text-sm'>
            {t(
              'Review platform quota adjustments, customer allocations, and reclaims. Usage charges are shown in bills.'
            )}
          </p>
        </div>
      </header>
      <div className='grid gap-3 @xl/content:grid-cols-3'>
        {[
          {
            title: t('Quota inflow'),
            value: totals?.inflow,
            Icon: ArrowDownLeft,
          },
          {
            title: t('Quota outflow'),
            value: totals ? -totals.outflow : undefined,
            Icon: ArrowUpRight,
          },
          {
            title: t('Net quota change'),
            value: totals?.net_quota,
            Icon: Wallet,
          },
        ].map(({ title, value, Icon }) => (
          <Card key={title} className='shadow-none'>
            <CardContent className='flex items-center gap-3 py-2'>
              <div className='bg-muted rounded-lg p-2'>
                <Icon
                  className='text-muted-foreground size-4'
                  aria-hidden='true'
                />
              </div>
              <div>
                <p className='text-muted-foreground text-xs'>{title}</p>
                <p className='mt-1 font-mono text-lg font-semibold tabular-nums'>
                  {value == null ? '—' : signedQuota(value)}
                </p>
              </div>
            </CardContent>
          </Card>
        ))}
      </div>
      <Card className='shadow-none'>
        <CardContent className='grid min-w-0 grid-cols-1 gap-3 pt-3'>
          <form
            className='flex flex-wrap items-end gap-3'
            onSubmit={(event) => {
              event.preventDefault()
              const agent = admin ? draft.agent.trim() : ''
              if (agent && !isValidFilterId(agent)) {
                toast.error(
                  [t('Reseller ID'), t('Please enter a valid number')].join(
                    ' · '
                  )
                )
                return
              }
              const next = { ...draft, agent }
              setDraft(next)
              setFilter(next)
              setPage(1)
            }}
          >
            <CompactDateTimeRangePicker
              start={draft.start}
              end={draft.end}
              onChange={({ start, end }) =>
                setDraft((current) => ({ ...current, start, end }))
              }
              showSeconds
              className='sm:w-auto sm:min-w-80'
            />
            <Label className='grid gap-1.5'>
              {t('Operation')}
              <select
                className='bg-background h-9 rounded-md border px-2 text-sm'
                value={draft.kind}
                onChange={(event) =>
                  setDraft({ ...draft, kind: event.target.value })
                }
              >
                <option value=''>{t('All types')}</option>
                <option value='platform'>{t('Platform adjustment')}</option>
                <option value='allocate'>{t('Allocate quota')}</option>
                <option value='reclaim'>{t('Reclaim quota')}</option>
              </select>
            </Label>
            {admin && (
              <div className='grid w-full min-w-0 gap-1.5 sm:w-64'>
                <Label htmlFor='credit-ledger-agent'>{t('Reseller ID')}</Label>
                <CostFilterInput
                  id='credit-ledger-agent'
                  field='agent_id'
                  label={t('Reseller ID')}
                  value={draft.agent}
                  onChange={(agent) =>
                    setDraft((current) => ({ ...current, agent }))
                  }
                />
              </div>
            )}
            <Button type='submit'>{t('Search')}</Button>
            <Button
              type='button'
              variant='outline'
              onClick={() => {
                setDraft(initial)
                setFilter(initial)
                setPage(1)
              }}
            >
              {t('Reset')}
            </Button>
          </form>
          <p className='text-muted-foreground text-xs'>
            {t(
              'Totals use the current filters and exclude API usage. Dates use your browser time zone.'
            )}
          </p>
          {credits.isLoading && (
            <p role='status' className='text-sm'>
              {t('Loading...')}
            </p>
          )}
          {credits.error && (
            <p role='alert' className='text-destructive text-sm'>
              {credits.error.message}
            </p>
          )}
          <Table>
            <TableHeader className='bg-muted/40'>
              <TableRow>
                <TableHead>{t('Date')}</TableHead>
                <TableHead>{t('Operation')}</TableHead>
                <TableHead>{t('Organization')}</TableHead>
                <TableHead>{t('Customer')}</TableHead>
                <TableHead className='text-end'>{t('Quota change')}</TableHead>
                <TableHead className='text-end'>
                  {t('Balance after change')}
                </TableHead>
                <TableHead>{t('Operator')}</TableHead>
                <TableHead>{t('Details')}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {credits.data?.items.map((row) => (
                <TableRow key={row.id}>
                  <TableCell>
                    <time
                      dateTime={new Date(row.created_at * 1000).toISOString()}
                    >
                      {new Date(row.created_at * 1000).toLocaleString()}
                    </time>
                  </TableCell>
                  <TableCell>
                    <Badge variant='outline'>
                      {t(
                        !(row.is_customer_transfer ?? row.customer_id)
                          ? 'Platform adjustment'
                          : row.amount > 0
                            ? 'Allocate quota'
                            : 'Reclaim quota'
                      )}
                    </Badge>
                  </TableCell>
                  <TableCell>
                    {row.agent_name ||
                      (admin && row.agent_id ? `#${row.agent_id}` : '—')}
                  </TableCell>
                  <TableCell>
                    {row.customer_name ||
                      (admin && row.customer_id ? `#${row.customer_id}` : '—')}
                  </TableCell>
                  <TableCell
                    className={`text-end font-mono tabular-nums ${row.amount > 0 ? 'text-destructive' : 'text-foreground'}`}
                  >
                    {signedQuota(-row.amount)}
                  </TableCell>
                  <TableCell className='text-end font-mono tabular-nums'>
                    {formatLogQuota(row.agent_quota)}
                  </TableCell>
                  <TableCell>
                    {row.operator_name ||
                      (admin && (row.operator_id || row.agent_id)
                        ? `#${row.operator_id || row.agent_id}`
                        : '—')}
                  </TableCell>
                  <TableCell>
                    <Popover>
                      <PopoverTrigger
                        render={
                          <Button
                            type='button'
                            size='sm'
                            variant='ghost'
                            className='gap-1 px-2'
                          />
                        }
                      >
                        {t('View')}
                        <ChevronDown aria-hidden='true' />
                      </PopoverTrigger>
                      <PopoverContent
                        align='end'
                        aria-label={t('Details')}
                        className='w-[min(20rem,calc(100vw-2rem))]'
                      >
                        <p className='font-medium'>{t('Details')}</p>
                        <p className='text-muted-foreground font-mono text-xs break-all select-text'>
                          {row.request_key}
                        </p>
                        {(row.is_customer_transfer ?? !!row.customer_id) && (
                          <p className='text-xs'>
                            {t('Customer balance after transfer')}:{' '}
                            {formatLogQuota(row.customer_quota)}
                          </p>
                        )}
                      </PopoverContent>
                    </Popover>
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
          {credits.data?.items.length === 0 && (
            <p className='text-muted-foreground py-4 text-center text-sm'>
              {t('No results found.')}
            </p>
          )}
          <div className='flex items-center justify-end gap-3'>
            <Button
              size='sm'
              variant='outline'
              disabled={page <= 1 || credits.isFetching}
              onClick={() => setPage(page - 1)}
            >
              {t('Previous')}
            </Button>
            <span className='text-muted-foreground text-sm'>
              {page} / {pageCount}
            </span>
            <Button
              size='sm'
              variant='outline'
              disabled={page >= pageCount || credits.isFetching}
              onClick={() => setPage(page + 1)}
            >
              {t('Next')}
            </Button>
          </div>
        </CardContent>
      </Card>
    </AgentPage>
  )
}
