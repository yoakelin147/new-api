import { useMemo } from 'react'
import { VChart } from '@visactor/react-vchart'
import { useTranslation } from 'react-i18next'
import {
  formatLogQuota,
  formatNumber,
  formatQuota,
  formatCompactNumber,
} from '@/lib/format'
import { VCHART_OPTION } from '@/lib/vchart'
import { useTheme } from '@/context/theme-provider'
import type { ChartSeries, Metric } from './usage-data'

const palette = [
  '#3275ed',
  '#14b89a',
  '#9373e7',
  '#f4ae48',
  '#50c4ed',
  '#e87da0',
  '#94a3b8',
]

export default function UsageChart(props: {
  dates: string[]
  series: ChartSeries[]
  metric: Metric
  type: 'bar' | 'area'
}) {
  const { t } = useTranslation()
  const { resolvedTheme } = useTheme()
  const labels = useMemo(
    () =>
      props.series.map((s) => (s.other ? t('Other') : s.name || t('Unknown'))),
    [props.series, t]
  )
  const spec = useMemo(() => {
    const currency = props.metric === 'quota'
    const format = currency ? formatLogQuota : formatNumber
    const tick = currency ? formatQuota : formatCompactNumber
    const values = props.dates.flatMap((date, i) =>
      props.series.map((s, index) => ({
        date: date.slice(5).replace('-', '/'),
        series: String(index),
        value: s.values[i],
      }))
    )
    const content = [
      {
        key: (row: Record<string, unknown>) => labels[Number(row?.series)],
        value: (row: Record<string, unknown>) => format(Number(row?.value)),
      },
    ]
    return {
      type: props.type,
      theme: resolvedTheme === 'dark' ? 'dark' : 'light',
      background: 'transparent',
      animation: false,
      data: [{ id: 'agent-usage', values }],
      padding: { top: 16, right: 16, bottom: 8, left: 10 },
      xField: 'date',
      yField: 'value',
      seriesField: 'series',
      stack: true,
      color: palette,
      legends: { visible: false },
      axes: [
        {
          orient: 'bottom',
          type: 'band',
          paddingInner: 0.28,
          label: { autoHide: true, autoRotate: false },
          tick: { visible: false },
        },
        {
          orient: 'left',
          type: 'linear',
          zero: true,
          tick: { visible: false },
          label: { formatMethod: (v: string | number) => tick(Number(v)) },
          grid: { style: { lineDash: [4, 4] } },
        },
      ],
      bar: {
        style: { cornerRadius: props.series.length === 1 ? [4, 4, 0, 0] : 0 },
      },
      area: { style: { fillOpacity: 0.48 } },
      line: { style: { lineWidth: 2 } },
      point: { visible: false },
      tooltip: {
        renderMode: 'canvas',
        activeType: ['dimension'],
        dimension: { content },
      },
    }
  }, [props, labels, resolvedTheme])
  return (
    <div className='min-w-0 px-2 pt-2 pb-3'>
      <div className='h-60 min-w-0 sm:h-72' aria-hidden='true'>
        <VChart
          // Remount when switching between a single series and a stacked chart.
          key={`${props.type}-${resolvedTheme}-${props.metric}-${props.series.length}-${props.dates.length}`}
          spec={spec}
          option={VCHART_OPTION}
        />
      </div>
      {labels.length > 1 && (
        <div className='flex flex-wrap items-center justify-center gap-x-4 gap-y-1 px-2 pt-2 text-xs'>
          {labels.map((name, i) => (
            <span
              key={i}
              title={name}
              className='inline-flex min-w-0 items-center gap-1.5'
            >
              <span
                aria-hidden='true'
                className='size-2.5 shrink-0 rounded-sm'
                style={{ backgroundColor: palette[i] }}
              />
              <span className='max-w-40 truncate'>{name}</span>
            </span>
          ))}
        </div>
      )}
      <table className='sr-only'>
        <thead>
          <tr>
            <th>{t('Date')}</th>
            {labels.map((name, i) => (
              <th key={i}>{name}</th>
            ))}
          </tr>
        </thead>
        <tbody>
          {props.dates.map((date, i) => (
            <tr key={date}>
              <th>{date}</th>
              {props.series.map((s, j) => (
                <td key={j}>
                  {props.metric === 'quota'
                    ? formatLogQuota(s.values[i])
                    : formatNumber(s.values[i])}
                </td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}
