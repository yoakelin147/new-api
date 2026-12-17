import { useId, useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import {
  ArrowRight,
  Building2,
  CalendarDays,
  ChartColumnIncreasing,
  Clock3,
  Tags,
  TrendingUp,
  Users,
  Wallet,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { useAuthStore } from '@/stores/auth-store'
import { formatLogQuota, formatNumber, formatQuota } from '@/lib/format'
import { cn } from '@/lib/utils'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { AgentPage } from './agent-page'
import { request } from './api'
import { ContractRates } from './contract-rates'
import type { AgentProfile } from './organization-groups'
import { summarize, type UsageReport } from './usage-data'
import {
  PeriodPicker,
  RefreshUsage,
  TrendPanel,
  UsageNotice,
} from './usage-panels'
import { useAgentUsage, type Period } from './use-agent-usage'

type Overview = {
  customers: number
  credits: { granted: number; allocated: number; reclaimed: number }
}

function Sparkline(props: { values: number[] }) {
  const id = useId()
  const low = Math.min(...props.values)
  const range = Math.max(...props.values) - low
  const points = props.values.map(
    (v, i) =>
      `${(i * 300) / Math.max(1, props.values.length - 1)},${36 - ((v - low) * 32) / (range || 1)}`
  )
  if (points.length === 1) points.push('300,36')
  const path = `M${points.join(' L')}`
  return (
    <svg
      aria-hidden='true'
      viewBox='0 0 300 42'
      preserveAspectRatio='none'
      className='mt-auto h-10 w-full overflow-visible'
    >
      <defs>
        <linearGradient id={id} x1='0' x2='0' y1='0' y2='1'>
          <stop offset='0%' stopColor='currentColor' stopOpacity='.22' />
          <stop offset='100%' stopColor='currentColor' stopOpacity='.01' />
        </linearGradient>
      </defs>
      <path d={`${path} L300,42 L0,42 Z`} fill={`url(#${id})`} />
      <path
        d={path}
        vectorEffect='non-scaling-stroke'
        stroke='currentColor'
        fill='none'
        strokeWidth='2.25'
        strokeLinecap='round'
        strokeLinejoin='round'
      />
    </svg>
  )
}

function UsageHighlights(props: { report: UsageReport }) {
  const { t } = useTranslation()
  const summary = summarize(props.report, 30)
  const cards = [
    {
      title: t('Today'),
      Icon: TrendingUp,
      color: 'text-info',
      point: summary.daily.at(-1)!,
      values: props.report.today,
    },
    {
      title: t('Yesterday'),
      Icon: Clock3,
      color: 'text-success',
      point: summary.daily.at(-2)!,
      values: props.report.yesterday,
    },
    {
      title: t('Past 30 days'),
      Icon: CalendarDays,
      color: 'text-violet-500',
      point: summary.total,
      values: summary.daily.map((p) => p.quota),
    },
  ]
  return (
    <div className='grid flex-1 grid-cols-2 gap-3 @2xl/org:grid-cols-3'>
      {cards.map(({ title, Icon, color, point, values }, i) => (
        <div
          key={title}
          className={cn(
            'flex min-w-0 flex-col gap-2 rounded-xl border px-3 py-3 sm:px-4',
            i === 2 && 'col-span-2 @2xl/org:col-span-1',
            color
          )}
        >
          <div className='flex items-center gap-2'>
            <span className='grid size-7 place-items-center rounded-full bg-current/10'>
              <Icon className='size-4' aria-hidden='true' />
            </span>
            <span className='text-muted-foreground text-sm font-medium'>
              {title}
            </span>
          </div>
          <div
            className='text-foreground text-xl font-semibold tracking-tight break-words tabular-nums sm:text-2xl'
            title={formatLogQuota(point.quota)}
          >
            {formatQuota(point.quota)}
          </div>
          <p className='text-muted-foreground mb-1 text-xs'>
            {t('Requests')} · {formatNumber(point.requests)}
          </p>
          <Sparkline values={values} />
        </div>
      ))}
    </div>
  )
}

export function OrganizationOverview() {
  const { t } = useTranslation()
  const user = useAuthStore((state) => state.auth.user)
  const [days, setDays] = useState<Period>(30)
  const profile = useQuery({
    queryKey: ['reseller', user?.id, 'profile'],
    queryFn: ({ signal }) =>
      request<AgentProfile>('get', '/api/agents/profile', undefined, signal),
  })
  const overview = useQuery({
    queryKey: ['reseller', user?.id, 'overview'],
    queryFn: ({ signal }) =>
      request<Overview>('get', '/api/agents/overview', undefined, signal),
  })
  const usage = useAgentUsage('model', 30)
  const summary = usage.data && summarize(usage.data, days)
  const groups = Object.entries(profile.data?.groups ?? {}).sort(([a], [b]) => {
    if (a === profile.data?.default_group) return -1
    if (b === profile.data?.default_group) return 1
    return a.localeCompare(b)
  })
  const credits = overview.data?.credits
  const busy = profile.isFetching || overview.isFetching || usage.isFetching
  const refresh = () => {
    void profile.refetch()
    void overview.refetch()
    void usage.refetch()
  }
  return (
    <AgentPage wide>
      <header className='flex flex-wrap items-center justify-between gap-2'>
        <h1
          id='agent-page-title'
          className='text-xl font-semibold tracking-tight sm:text-2xl'
        >
          {t('Organization overview')}
        </h1>
        <div className='flex gap-2'>
          <RefreshUsage busy={busy} onClick={refresh} />
          <Button
            render={
              <Link to='/agents/$section' params={{ section: 'dashboard' }} />
            }
          >
            <ChartColumnIncreasing aria-hidden='true' />
            {t('Dashboard')}
          </Button>
        </div>
      </header>
      <UsageNotice
        error={profile.error || overview.error || usage.error}
        partial={usage.data?.partial}
        retry={refresh}
      />
      <Card className='flex-row flex-wrap items-center justify-between gap-3 px-4 sm:px-5'>
        <div className='flex min-w-0 items-center gap-3'>
          <span className='bg-info/10 text-info grid size-11 shrink-0 place-items-center rounded-xl'>
            <Building2 className='size-6' aria-hidden='true' />
          </span>
          <div className='min-w-0'>
            <div className='flex min-w-0 items-center gap-2'>
              <span className='truncate text-lg font-semibold'>
                {user?.display_name || user?.username}
              </span>
              {user?.status === 1 && (
                <Badge
                  variant='secondary'
                  className='bg-success/10 text-success'
                >
                  <span className='bg-success size-1.5 rounded-full' />
                  {t('Enabled')}
                </Badge>
              )}
            </div>
            <p className='text-muted-foreground truncate text-xs'>
              {user?.username} · {t('Default group')}{' '}
              {profile.data?.default_group ?? '—'}
            </p>
          </div>
        </div>
        <div className='flex flex-wrap items-center gap-x-3 gap-y-1 sm:gap-x-6'>
          {[
            {
              Icon: Users,
              label: t('My customers'),
              section: 'customers',
              value: overview.data?.customers,
            },
            {
              Icon: Tags,
              label: t('Authorized groups'),
              section: 'pricing',
              value: profile.data && groups.length,
            },
          ].map(({ label, value, Icon, section }) => (
            <Link
              key={section}
              to='/agents/$section'
              params={{ section }}
              className='text-muted-foreground hover:text-info flex items-center gap-2 py-1 text-sm transition-colors'
            >
              <Icon className='size-4' aria-hidden='true' />
              {label}
              <strong className='text-foreground text-lg tabular-nums'>
                {value ?? '—'}
              </strong>
            </Link>
          ))}
        </div>
      </Card>
      <Card className='grid min-w-0 grid-cols-1 gap-0 py-0 @4xl/org:grid-cols-[minmax(0,1fr)_minmax(265px,25%)]'>
        <div className='flex min-w-0 flex-col gap-4 p-4 sm:p-5'>
          <div className='flex flex-wrap items-center justify-between gap-2'>
            <h2 className='text-base font-semibold'>{t('Customer usage')}</h2>
            <Link
              to='/agents/$section'
              params={{ section: 'customer-bills' }}
              className='text-muted-foreground hover:text-info inline-flex items-center gap-1.5 text-sm'
            >
              {t('Customer bills')}
              <ArrowRight aria-hidden='true' className='size-4' />
            </Link>
          </div>
          {usage.data && <UsageHighlights report={usage.data} />}
          {usage.isLoading && <Skeleton className='h-44' />}
        </div>
        <aside className='bg-info/5 flex min-w-0 flex-col gap-3 border-t p-4 sm:p-5 @4xl/org:border-s @4xl/org:border-t-0'>
          <div className='text-muted-foreground flex items-center gap-2 text-sm'>
            <Wallet className='text-info size-4' aria-hidden='true' />
            {t('Available allocation balance')}
          </div>
          <strong
            className='text-2xl tracking-tight break-words tabular-nums sm:text-3xl'
            title={profile.data && formatLogQuota(profile.data.quota)}
          >
            {profile.data ? formatQuota(profile.data.quota) : '—'}
          </strong>
          <dl className='grid gap-2 pb-1'>
            {[
              { label: t('Total credit granted'), value: credits?.granted },
              { label: t('Total allocated'), value: credits?.allocated },
              { label: t('Total reclaimed'), value: credits?.reclaimed },
            ].map(({ label, value }) => (
              <div
                key={label}
                className='flex flex-wrap items-center justify-between gap-x-2'
              >
                <dt className='text-muted-foreground text-sm'>{label}</dt>
                <dd
                  className='font-medium tabular-nums'
                  title={value != null ? formatLogQuota(value) : undefined}
                >
                  {value == null ? '—' : formatQuota(value)}
                </dd>
              </div>
            ))}
          </dl>
          <Button
            variant='outline'
            className='mt-auto justify-between'
            render={
              <Link to='/agents/$section' params={{ section: 'transfers' }} />
            }
          >
            {t('Credit ledger')}
            <ArrowRight aria-hidden='true' />
          </Button>
        </aside>
      </Card>
      {summary && (
        <TrendPanel
          data={summary}
          controls={<PeriodPicker days={days} onChange={setDays} />}
        />
      )}
      {usage.isLoading && <Skeleton className='h-80' />}
      <ContractRates
        profile={profile.data}
        loading={profile.isLoading}
        groups={groups}
      />
    </AgentPage>
  )
}
