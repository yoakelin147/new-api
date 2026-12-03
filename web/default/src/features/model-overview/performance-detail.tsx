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
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { CartesianGrid, Line, LineChart, Tooltip, XAxis, YAxis } from 'recharts'
import { Button } from '@/components/ui/button'
import { ChartContainer } from '@/components/ui/chart'
import { Skeleton } from '@/components/ui/skeleton'
import {
  useModelPerformanceDetail,
  type ModelPerformance,
  type PerformanceKind,
  type PerformanceMetric,
} from './api'
import { displayPerformance, performanceMetrics } from './metrics'
import { overviewSelectClass } from './pagination'

export function ModelPerformanceDetail({
  row,
  kind,
  hours,
  group,
  initialMetric,
}: {
  row: ModelPerformance
  kind: PerformanceKind
  hours: number
  group: string
  initialMetric: PerformanceMetric
}) {
  const { t, i18n } = useTranslation()
  const [metric, setMetric] = useState(initialMetric)
  const detail = useModelPerformanceDetail(row.model_name, kind, hours, group)
  const metrics = performanceMetrics(t, kind)
  const locale = i18n.language
  const date = new Intl.DateTimeFormat(locale, {
    month: 'numeric',
    day: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
  })
  const time = new Intl.DateTimeFormat(locale, {
    hour: '2-digit',
    minute: '2-digit',
  })
  const series =
    detail.data?.series.map((point) => ({
      ts: point.ts,
      value: kind === 'relay' && point.samples === 0 ? null : point[metric],
    })) ?? []
  const label = metrics[metric]
  return (
    <div className='space-y-5 px-4 pb-6'>
      <dl className='bg-border grid grid-cols-2 gap-px overflow-hidden rounded-xl border sm:grid-cols-3'>
        {(Object.entries(metrics) as [PerformanceMetric, string][]).map(
          ([key, name]) => (
            <div key={key} className='bg-card p-3'>
              <dt className='text-muted-foreground text-xs'>{name}</dt>
              <dd className='mt-1 text-lg font-semibold tabular-nums'>
                {displayPerformance(row[key], key, locale)}
              </dd>
            </div>
          )
        )}
        {kind === 'tasks' && (
          <div className='bg-card p-3'>
            <dt className='text-muted-foreground text-xs'>
              {t('Finished tasks')}
            </dt>
            <dd className='mt-1 text-lg font-semibold tabular-nums'>
              {row.samples.toLocaleString(locale)}
            </dd>
          </div>
        )}
      </dl>
      <section aria-label={t('Call Trend')} className='space-y-2'>
        <div className='flex flex-wrap items-center justify-between gap-2'>
          <h3 className='font-semibold'>{t('Call Trend')}</h3>
          <select
            className={overviewSelectClass}
            aria-label={t('Trend metric')}
            value={metric}
            onChange={(event) =>
              setMetric(event.target.value as PerformanceMetric)
            }
          >
            {Object.entries(metrics).map(([key, name]) => (
              <option key={key} value={key}>
                {name}
              </option>
            ))}
          </select>
        </div>
        {detail.data && (
          <p className='text-muted-foreground text-xs'>
            {date.format(detail.data.start * 1000)} –{' '}
            {date.format(detail.data.end * 1000)}
          </p>
        )}
        {detail.isPending ? (
          <Skeleton className='h-52 w-full' />
        ) : detail.isError ? (
          <div role='alert' className='flex flex-wrap items-center gap-2'>
            <p>{t('Unable to load model overview')}</p>
            <Button
              size='sm'
              variant='outline'
              onClick={() => void detail.refetch()}
            >
              {t('Retry')}
            </Button>
          </div>
        ) : series.some((point) => point.value != null) ? (
          <ChartContainer
            config={{ value: { label, color: 'var(--color-indigo-500)' } }}
            className='aspect-auto h-56 w-full'
          >
            <LineChart
              data={series}
              margin={{ left: 0, right: 12, top: 10, bottom: 0 }}
            >
              <CartesianGrid vertical={false} />
              <XAxis
                dataKey='ts'
                tickFormatter={(ts: number) => time.format(ts * 1000)}
                tickLine={false}
                axisLine={false}
                minTickGap={24}
              />
              <YAxis
                width={58}
                domain={metric === 'success_rate' ? [0, 100] : [0, 'auto']}
                tickFormatter={(value: number) =>
                  displayPerformance(value, metric, locale)
                }
                tickLine={false}
                axisLine={false}
              />
              <Tooltip
                labelFormatter={(ts) => date.format(Number(ts) * 1000)}
                formatter={(v) => [
                  displayPerformance(
                    typeof v === 'number' ? v : null,
                    metric,
                    locale
                  ),
                  label,
                ]}
                contentStyle={{
                  background: 'var(--popover)',
                  color: 'var(--popover-foreground)',
                  borderColor: 'var(--border)',
                  borderRadius: 8,
                }}
              />
              <Line
                dataKey='value'
                type='linear'
                stroke='var(--color-value)'
                strokeWidth={2}
                dot={{ r: 2 }}
                connectNulls={false}
                isAnimationActive={false}
              />
            </LineChart>
          </ChartContainer>
        ) : (
          <p className='text-muted-foreground rounded-lg border px-4 py-12 text-center text-sm'>
            {t('No data')}
          </p>
        )}
      </section>
      {kind === 'tasks' && (
        <p className='text-muted-foreground text-xs'>
          {t(
            'Task success is based on finished tasks. Completion time is measured for successful tasks only.'
          )}
        </p>
      )}
    </div>
  )
}
