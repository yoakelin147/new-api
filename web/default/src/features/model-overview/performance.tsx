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
import { useTranslation } from 'react-i18next'
import type {
  ModelPerformance,
  PerformanceChart,
  PerformanceKind,
  PerformanceMetric,
} from './api'
import { displayPerformance, performanceMetrics } from './metrics'

export function ModelPerformanceChart(props: {
  data: PerformanceChart
  kind: PerformanceKind
  metric: PerformanceMetric
  onSelect: (row: ModelPerformance) => void
}) {
  const { t, i18n } = useTranslation()
  const { metric, data } = props
  const heading = performanceMetrics(t, props.kind)[metric]
  const rows = data.page.items
  const format = (value: number | null) =>
    displayPerformance(value, metric, i18n.language)
  const percent = metric === 'success_rate'
  const largest = rows[0]?.[metric] ?? 0
  const power = 10 ** Math.floor(Math.log10(largest || 1))
  const ceiling = percent
    ? 100
    : ([1, 2, 2.5, 4, 5, 8, 10].find((step) => step * power >= largest) ?? 10) *
      power
  const grid =
    'grid grid-cols-[minmax(0,1fr)_auto] items-center gap-x-2 sm:grid-cols-[minmax(8rem,1fr)_minmax(0,2.2fr)_minmax(4.5rem,auto)] sm:gap-x-3'
  return (
    <figure
      className='min-w-0'
      aria-label={`${heading} · ${t('Model ranking')}`}
    >
      <figcaption className='mb-3 flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1'>
        <span className='text-sm font-semibold'>
          {heading} · {t('Model ranking')}
        </span>
        <span className='text-muted-foreground text-xs'>
          {t('Select a model bar to view its performance details.')}
          {' · '}
          {t(percent ? 'Scale: 0–100%' : 'Scale: current page')}
        </span>
      </figcaption>
      <div className='bg-muted/25 space-y-1 rounded-lg p-2 sm:p-3'>
        <div
          className={`${grid} text-muted-foreground border-b pb-2 text-xs`}
          aria-hidden='true'
        >
          <span className='hidden pl-2 sm:block'>{t('Model')}</span>
          <span className='flex justify-between gap-2 px-2 tabular-nums sm:px-0'>
            <span>{format(0)}</span>
            {(metric !== 'requests' || ceiling >= 4) && (
              <span>{format(ceiling / 2)}</span>
            )}
            <span>{format(ceiling)}</span>
          </span>
          <span />
        </div>
        {rows.map((row, index) => {
          const value = row[metric]
          const formatted = format(value)
          return (
            <button
              key={row.model_name}
              type='button'
              aria-label={`${row.model_name} · ${formatted}`}
              onClick={() => props.onSelect(row)}
              className={`${grid} hover:bg-muted focus-visible:ring-ring group min-h-11 w-full cursor-pointer rounded-md px-2 py-1.5 text-start focus-visible:ring-2 focus-visible:outline-none sm:min-h-9`}
            >
              <span className='col-span-2 flex min-w-0 items-baseline gap-2 text-xs sm:col-span-1 sm:text-sm'>
                <span
                  className='text-muted-foreground shrink-0 text-xs tabular-nums'
                  aria-hidden='true'
                >
                  {(
                    (data.page.page - 1) * data.page.page_size +
                    index +
                    1
                  ).toLocaleString(i18n.language)}
                </span>
                <span className='min-w-0 font-medium [overflow-wrap:anywhere]'>
                  {row.model_name}
                </span>
              </span>
              <span
                className='block h-3 min-w-0 rounded-sm bg-indigo-500/12'
                aria-hidden='true'
              >
                <span
                  className='block h-full rounded-sm bg-indigo-500/85 group-hover:bg-indigo-600 group-focus-visible:bg-indigo-600 motion-safe:transition-colors dark:bg-indigo-400/75'
                  style={{
                    width: `${Math.min(100, ((value ?? 0) / ceiling) * 100)}%`,
                  }}
                />
              </span>
              <span className='text-right text-xs font-semibold whitespace-nowrap tabular-nums'>
                {formatted}
              </span>
            </button>
          )
        })}
      </div>
    </figure>
  )
}
