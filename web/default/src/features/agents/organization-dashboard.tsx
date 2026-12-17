import { useState } from 'react'
import {
  Activity,
  ArrowUpRight,
  Box,
  ChartColumn,
  Clock3,
  Coins,
  Gauge,
  Hash,
  HeartPulse,
  Layers,
  Timer,
  Users,
  Zap,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'
import {
  formatLogQuota,
  formatNumber,
  formatPercent,
  formatQuota,
} from '@/lib/format'
import { cn } from '@/lib/utils'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { AgentPage } from './agent-page'
import { GroupPager } from './group-pagination'
import { CustomerPicker, type CustomerFilter } from './usage-customer-picker'
import {
  summarize,
  usageRates,
  type Dimension,
  type Metric,
  type UsageReport,
  type Summary,
  type UsagePoint,
} from './usage-data'
import {
  Choices,
  PeriodPicker,
  RefreshUsage,
  TrendPanel,
  UsageNotice,
} from './usage-panels'
import { useAgentUsage, type Period } from './use-agent-usage'

function Performance(props: {
  point: UsagePoint
  report: UsageReport
  models: Summary['series']
  select: (name: string) => void
}) {
  const { t, i18n } = useTranslation()
  const reporting = props.report.error_logging && !props.report.partial
  const rates = usageRates(props.point, reporting)
  const stats = [
    {
      label: t('Success rate'),
      value: rates.success == null ? '—' : formatPercent(rates.success * 100),
      Icon: Activity,
      color: 'text-success',
    },
    {
      label: t('Average latency'),
      value: rates.latency == null ? '—' : `${formatNumber(rates.latency)} s`,
      Icon: Timer,
      color: 'text-warning',
    },
    {
      label: t('Throughput'),
      value:
        rates.throughput == null
          ? '—'
          : `${formatNumber(rates.throughput)} t/s`,
      Icon: Gauge,
      color: 'text-info',
    },
  ]
  return (
    <Card className='gap-2 px-4 sm:px-5'>
      <div className='flex flex-wrap items-center gap-x-6 gap-y-3'>
        <h2 className='flex items-center gap-2 font-semibold'>
          <HeartPulse className='text-success size-5' aria-hidden='true' />
          {t('Performance health')}
        </h2>
        {stats.map(({ label, value, Icon, color }) => (
          <div className='flex items-center gap-2' key={label}>
            <Icon aria-hidden='true' className={cn('size-4', color)} />
            <span className='text-muted-foreground'>{label}</span>
            <strong className='tabular-nums'>{value}</strong>
          </div>
        ))}
        <span className='text-muted-foreground flex items-center gap-1.5 text-xs @4xl/org:ms-auto'>
          <Clock3 className='size-3.5' aria-hidden='true' />
          {t('Last updated:')}{' '}
          {new Date(props.report.as_of * 1000).toLocaleString(i18n.language, {
            month: 'short',
            day: 'numeric',
            hour: '2-digit',
            minute: '2-digit',
          })}
        </span>
      </div>
      {reporting && props.models.length > 1 && (
        <div className='flex flex-wrap items-center gap-2'>
          {props.models.slice(0, 5).map((model) => {
            const success = usageRates(model.total, true).success
            if (model.other || success == null) return null
            return (
              <Button
                key={model.name}
                size='sm'
                variant='secondary'
                onClick={() => props.select(model.name)}
                className='max-w-full'
              >
                <span className='max-w-44 truncate'>
                  {model.name || t('Unknown')}
                </span>
                <span className='text-success tabular-nums'>
                  {formatPercent(success * 100)}
                </span>
              </Button>
            )
          })}
        </div>
      )}
      <p className='text-muted-foreground text-xs'>
        {reporting
          ? t(
              'Success rate is estimated from usage and error logs, including retries.'
            )
          : t(
              'Success rate is unavailable without complete error and usage logs.'
            )}
      </p>
    </Card>
  )
}

function Metrics(props: { point: UsagePoint; minutes: number }) {
  const { t, i18n } = useTranslation()
  const number = new Intl.NumberFormat(i18n.language, {
    notation: 'compact',
    maximumFractionDigits: 2,
  })
  const point = props.point
  const cards = [
    {
      Icon: Hash,
      label: t('Requests'),
      value: formatNumber(point.requests),
      color: 'text-info bg-info/10',
    },
    {
      Icon: Coins,
      label: t('Customer Consumption'),
      value: formatQuota(point.quota),
      exact: formatLogQuota(point.quota),
      color: 'text-success bg-success/10',
    },
    {
      Icon: Box,
      label: t('Total Tokens'),
      value: number.format(point.tokens),
      exact: formatNumber(point.tokens),
      color: 'text-violet-500 bg-violet-500/10',
    },
    {
      Icon: Gauge,
      label: t('Average RPM'),
      value: formatNumber(point.requests / props.minutes),
      color: 'text-info bg-info/10',
    },
    {
      Icon: Zap,
      label: t('Average TPM'),
      value: number.format(point.tokens / props.minutes),
      exact: formatNumber(point.tokens / props.minutes),
      color: 'text-warning bg-warning/10',
    },
  ]
  return (
    <Card className='bg-border grid grid-cols-2 gap-px py-0 @3xl/org:grid-cols-5'>
      {cards.map(({ Icon, label, value, exact, color }, i) => (
        <div
          key={label}
          className={cn(
            'bg-card flex min-w-0 flex-col gap-2 p-4 sm:p-5',
            i === 4 && 'col-span-2 @3xl/org:col-span-1'
          )}
        >
          <div className='text-muted-foreground flex items-center gap-2'>
            <span
              className={cn(
                'grid size-8 shrink-0 place-items-center rounded-full',
                color
              )}
            >
              <Icon className='size-4' aria-hidden='true' />
            </span>
            {label}
          </div>
          <span
            title={exact ?? value}
            className='text-xl font-semibold tracking-tight break-words tabular-nums sm:text-2xl'
          >
            {value}
          </span>
        </div>
      ))}
    </Card>
  )
}

function Breakdown(props: {
  data: Summary
  dimension: Dimension
  focus?: string
  select: (name?: string) => void
}) {
  const { t } = useTranslation()
  const [page, setPage] = useState(1)
  const pages = Math.ceil(props.data.series.length / 6)
  const current = Math.min(page, pages)
  const peak = Math.max(
    1,
    ...props.data.series.map((s) => Math.abs(s.total.quota))
  )
  const label = {
    model: t('Model'),
    customer: t('Customer'),
    group: t('Group'),
  }
  if (!pages) return null
  return (
    <Card className='gap-2 px-4 sm:px-5'>
      <div className='flex flex-wrap items-center justify-between gap-2'>
        <h2 className='text-base font-semibold'>{t('Spending breakdown')}</h2>
        {pages > 1 && (
          <GroupPager page={current} total={pages} onChange={setPage} />
        )}
      </div>
      <div className='text-muted-foreground grid grid-cols-[minmax(0,1fr)_auto] gap-4 px-2 py-1 text-xs @2xl/org:grid-cols-[minmax(0,1fr)_7rem_8rem_9rem_1rem]'>
        <span>{label[props.dimension]}</span>
        <span className='hidden text-end @2xl/org:block'>{t('Requests')}</span>
        <span className='hidden text-end @2xl/org:block'>
          {t('Total Tokens')}
        </span>
        <span className='text-end'>{t('Customer Consumption')}</span>
      </div>
      {props.data.series.slice((current - 1) * 6, current * 6).map((s, i) => {
        const selected = !s.other && props.focus === s.name
        const name = s.name || t('Unknown')
        const title = s.other ? t('Other') : name
        return (
          <button
            type='button'
            key={i}
            aria-pressed={selected}
            disabled={s.other}
            onClick={() => props.select(selected ? undefined : s.name)}
            className={cn(
              'enabled:hover:bg-muted grid min-w-0 grid-cols-[minmax(0,1fr)_auto] items-center gap-4 rounded-lg px-2 py-2 text-start tabular-nums transition-colors @2xl/org:grid-cols-[minmax(0,1fr)_7rem_8rem_9rem_1rem]',
              selected && 'bg-info/10'
            )}
          >
            <span className='grid min-w-0 gap-2'>
              <span className='truncate font-medium' title={title}>
                {title}
              </span>
              <span className='bg-muted h-1.5 rounded-full'>
                <span
                  className={cn(
                    'block h-full rounded-full',
                    s.total.quota < 0 ? 'bg-warning' : 'bg-info'
                  )}
                  style={{
                    width: `${(Math.abs(s.total.quota) / peak) * 100}%`,
                  }}
                />
              </span>
            </span>
            <span className='hidden text-end @2xl/org:block'>
              {formatNumber(s.total.requests)}
            </span>
            <span className='hidden text-end @2xl/org:block'>
              {formatNumber(s.total.tokens)}
            </span>
            <strong className='text-end' title={formatLogQuota(s.total.quota)}>
              {formatQuota(s.total.quota)}
            </strong>
            {!s.other && (
              <ArrowUpRight
                className='text-muted-foreground hidden size-4 @2xl/org:block'
                aria-hidden='true'
              />
            )}
          </button>
        )
      })}
    </Card>
  )
}

function Analysis(props: { report: UsageReport; dimension: Dimension }) {
  const { t } = useTranslation()
  const [metric, setMetric] = useState<Metric>('quota')
  const [focus, setFocus] = useState<string>()
  const data = summarize(props.report, props.report.dates.length)
  const index = data.series.findIndex((s) => !s.other && s.name === focus)
  const active = data.series[index]
  const point = active?.total ?? data.total
  const select = (name?: string) => {
    setFocus(name)
    document.getElementById('agent-page-title')?.scrollIntoView({
      block: 'start',
      behavior: window.matchMedia('(prefers-reduced-motion: reduce)').matches
        ? 'instant'
        : 'smooth',
    })
  }
  return (
    <div className='motion-safe:animate-in motion-safe:fade-in grid min-w-0 grid-cols-1 gap-4 motion-safe:duration-200'>
      {active && (
        <div className='bg-info/5 flex min-w-0 items-center justify-between gap-2 rounded-xl border px-4 py-2 text-sm'>
          <strong className='truncate'>{active.name || t('Unknown')}</strong>
          <Button
            variant='outline'
            size='sm'
            onClick={() => setFocus(undefined)}
          >
            {t('Show all')}
          </Button>
        </div>
      )}
      <Performance
        report={props.report}
        point={point}
        models={!active && props.dimension === 'model' ? data.series : []}
        select={select}
      />
      <Metrics point={point} minutes={data.minutes} />
      <TrendPanel
        data={data}
        metric={metric}
        focus={index < 0 ? undefined : index}
        controls={
          <Choices<Metric>
            value={metric}
            label={t('Metric')}
            onChange={setMetric}
            options={[
              { value: 'quota', label: t('Cost') },
              { value: 'requests', label: t('Requests') },
              { value: 'tokens', label: t('Tokens') },
            ]}
          />
        }
      />
      <Breakdown
        data={data}
        dimension={props.dimension}
        focus={focus}
        select={select}
      />
    </div>
  )
}

export function OrganizationDashboard() {
  const { t } = useTranslation()
  const [dimension, setDimension] = useState<Dimension>('model')
  const [days, setDays] = useState<Period>(30)
  const [customer, setCustomer] = useState<CustomerFilter>()
  const usage = useAgentUsage(dimension, days, customer?.id)
  return (
    <AgentPage wide>
      <header className='flex flex-wrap items-center justify-between gap-3'>
        <div>
          <h1
            className='text-xl font-semibold tracking-tight sm:text-2xl'
            id='agent-page-title'
          >
            {t('Dashboard')}
          </h1>
          <p className='text-muted-foreground mt-1 text-sm'>
            {t(
              'Customer usage only. Refunds reduce spending. Your own usage is excluded.'
            )}
          </p>
        </div>
        <div className='flex flex-wrap items-center gap-2'>
          <CustomerPicker value={customer} onChange={setCustomer} />
          <RefreshUsage
            busy={usage.isFetching}
            onClick={() => void usage.refetch()}
          />
        </div>
      </header>
      <div className='flex flex-wrap items-center justify-between gap-2'>
        <Choices<Dimension>
          label={t('Analysis dimension')}
          value={dimension}
          onChange={setDimension}
          options={[
            {
              value: 'model',
              label: t('Model calls'),
              icon: <ChartColumn aria-hidden='true' />,
            },
            {
              value: 'customer',
              label: t('Customer analytics'),
              icon: <Users aria-hidden='true' />,
            },
            {
              value: 'group',
              label: t('Group analytics'),
              icon: <Layers aria-hidden='true' />,
            },
          ]}
        />
        <PeriodPicker days={days} onChange={setDays} />
      </div>
      <UsageNotice
        error={usage.error}
        partial={usage.data?.partial}
        retry={() => void usage.refetch()}
      />
      {usage.isLoading && (
        <div role='status' aria-label={t('Loading...')} className='grid gap-4'>
          <Skeleton className='h-20' />
          <Skeleton className='h-28' />
          <Skeleton className='h-80' />
        </div>
      )}
      {usage.data && (
        <Analysis
          key={`${dimension}-${days}-${customer?.id ?? ''}`}
          report={usage.data}
          dimension={dimension}
        />
      )}
    </AgentPage>
  )
}
