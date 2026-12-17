import { lazy, Suspense, useState, type ReactNode } from 'react'
import {
  Activity,
  ChartArea,
  ChartColumn,
  ChartNoAxesCombined,
  RefreshCw,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { formatLogQuota, formatNumber } from '@/lib/format'
import { cn } from '@/lib/utils'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { distribution, type Metric, type Summary } from './usage-data'
import type { Period } from './use-agent-usage'

const UsageChart = lazy(() => import('./usage-chart'))

export function Choices<T extends string | number>(props: {
  label: string
  value: T
  options: readonly { value: T; label: string; icon?: ReactNode }[]
  onChange: (value: T) => void
}) {
  return (
    <div
      role='group'
      aria-label={props.label}
      className='bg-muted flex max-w-full flex-wrap items-center gap-0.5 rounded-lg p-1'
    >
      {props.options.map((item) => (
        <Button
          key={item.value}
          type='button'
          size='sm'
          variant='ghost'
          aria-pressed={props.value === item.value}
          onClick={() => props.onChange(item.value)}
          className={cn(
            'flex-1',
            props.value === item.value
              ? 'bg-background hover:bg-background shadow-sm'
              : 'text-muted-foreground'
          )}
        >
          {item.icon}
          {item.label}
        </Button>
      ))}
    </div>
  )
}

export function PeriodPicker(props: {
  days: Period
  onChange: (days: Period) => void
}) {
  const { t } = useTranslation()
  return (
    <Choices<Period>
      label={t('Time range')}
      value={props.days}
      onChange={props.onChange}
      options={[
        { value: 7, label: t('7 Days') },
        { value: 14, label: t('14 Days') },
        { value: 30, label: t('30 Days') },
      ]}
    />
  )
}

export function RefreshUsage(props: { busy: boolean; onClick: () => void }) {
  const { t } = useTranslation()
  return (
    <Button
      variant='outline'
      size='icon'
      aria-label={t('Refresh')}
      title={t('Refresh')}
      disabled={props.busy}
      onClick={props.onClick}
    >
      <RefreshCw
        aria-hidden='true'
        className={cn(props.busy && 'motion-safe:animate-spin')}
      />
    </Button>
  )
}

export function UsageNotice(props: {
  error?: Error | null
  partial?: boolean
  retry: () => void
}) {
  const { t } = useTranslation()
  if (props.error)
    return (
      <div
        role='alert'
        className='text-destructive flex items-center gap-3 text-sm'
      >
        {t('Failed to load data')}
        <Button variant='outline' size='sm' onClick={props.retry}>
          {t('Retry')}
        </Button>
      </div>
    )
  if (props.partial)
    return (
      <p role='status' className='text-muted-foreground text-sm'>
        {t('Some usage records may be unavailable.')}
      </p>
    )
  return null
}

export function TrendPanel(props: {
  data: Summary
  controls?: ReactNode
  metric?: Metric
  focus?: number
}) {
  const { t } = useTranslation()
  const [type, setType] = useState<'bar' | 'area'>('bar')
  const metric = props.metric ?? 'quota'
  const detail = props.metric != null
  const focus = props.focus == null ? undefined : props.data.series[props.focus]
  const total = (focus?.total ?? props.data.total)[metric]
  const series = detail
    ? distribution(focus ? [focus] : props.data.series, metric)
    : [
        {
          name: t('Customer Consumption'),
          values: props.data.daily.map((p) => p.quota),
        },
      ]
  const titles = {
    quota: t('Quota Distribution'),
    requests: t('Requests'),
    tokens: t('Total Tokens'),
  }
  return (
    <Card className='min-w-0 gap-0 py-0'>
      <div className='flex flex-wrap items-center justify-between gap-2 border-b px-4 py-3 sm:px-5'>
        <div className='flex min-w-0 flex-wrap items-center gap-x-3 gap-y-1'>
          <h2 className='flex items-center gap-2 font-semibold'>
            <ChartNoAxesCombined
              className='text-info size-4'
              aria-hidden='true'
            />
            {detail ? titles[metric] : t('Spending trend')}
          </h2>
          {focus && (
            <span className='max-w-60 truncate font-medium'>
              {focus.other ? t('Other') : focus.name || t('Unknown')}
            </span>
          )}
          <span className='text-muted-foreground text-xs tabular-nums'>
            {t('Total:')}{' '}
            {metric === 'quota' ? formatLogQuota(total) : formatNumber(total)}
          </span>
          {!detail && (
            <span className='text-muted-foreground inline-flex items-center gap-1.5 text-xs tabular-nums'>
              <Activity aria-hidden='true' className='size-3.5' />
              {t('Average RPM')}{' '}
              {formatNumber(props.data.total.requests / props.data.minutes)} ·{' '}
              {t('Average TPM')}{' '}
              {formatNumber(props.data.total.tokens / props.data.minutes)}
            </span>
          )}
        </div>
        <div className='flex flex-wrap items-center gap-2'>
          {props.controls}
          <Choices<'bar' | 'area'>
            label={t('Chart type')}
            value={type}
            onChange={setType}
            options={[
              {
                value: 'bar',
                label: t('Bar Chart'),
                icon: <ChartColumn aria-hidden='true' />,
              },
              {
                value: 'area',
                label: t('Area Chart'),
                icon: <ChartArea aria-hidden='true' />,
              },
            ]}
          />
        </div>
      </div>
      {props.data.series.length > 0 ? (
        <Suspense fallback={<Skeleton className='m-4 h-64' />}>
          <UsageChart
            dates={props.data.dates}
            series={series}
            metric={metric}
            type={type}
          />
        </Suspense>
      ) : (
        <div className='text-muted-foreground grid min-h-56 place-items-center p-6 text-center'>
          {t(
            'No usage logs available. Logs will appear here once API calls are made.'
          )}
        </div>
      )}
    </Card>
  )
}
