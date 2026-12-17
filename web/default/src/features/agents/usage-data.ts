export type Dimension = 'model' | 'customer' | 'group'
export type Metric = 'quota' | 'requests' | 'tokens'
export type UsagePoint = Record<
  Metric | 'errors' | 'seconds' | 'output',
  number
>
type Series = { name: string; other?: boolean; points: UsagePoint[] }
export type UsageReport = {
  dates: string[]
  starts: number[]
  as_of: number
  error_logging: boolean
  partial: boolean
  today: number[]
  yesterday: number[]
  series: Series[]
}

function sum(points: UsagePoint[]): UsagePoint {
  const total = {
    quota: 0,
    requests: 0,
    tokens: 0,
    errors: 0,
    seconds: 0,
    output: 0,
  }
  for (const point of points) {
    total.quota += point.quota
    total.requests += point.requests
    total.tokens += point.tokens
    total.errors += point.errors
    total.seconds += point.seconds
    total.output += point.output
  }
  return total
}

export function summarize(report: UsageReport, days: number) {
  const dates = report.dates.slice(-days)
  const series = report.series
    .map((row) => {
      const points = row.points.slice(-days)
      return { ...row, points, total: sum(points) }
    })
    .sort(
      (a, b) =>
        Number(!!a.other) - Number(!!b.other) || b.total.quota - a.total.quota
    )
  const daily = dates.map((_, i) => sum(series.map((row) => row.points[i])))
  const minutes = Math.max(
    1,
    (report.as_of - report.starts[report.dates.length - dates.length]) / 60
  )
  return { dates, daily, minutes, series, total: sum(daily) }
}

export type Summary = ReturnType<typeof summarize>

export function usageRates(point: UsagePoint, errorLogging: boolean) {
  const attempts = point.requests + point.errors
  return {
    success: errorLogging && attempts > 0 ? point.requests / attempts : null,
    latency: point.requests > 0 ? point.seconds / point.requests : null,
    throughput: point.seconds > 0 ? point.output / point.seconds : null,
  }
}

export type ChartSeries = { name: string; other?: boolean; values: number[] }

// Limit the legend without dropping long-tail usage or counting the server's remainder twice.
export function distribution(
  series: Summary['series'],
  metric: Metric
): ChartSeries[] {
  const count = series.length > 7 ? 6 : series.length
  const visible = series.slice(0, count).map((row) => ({
    name: row.name,
    other: row.other,
    values: row.points.map((p) => p[metric]),
  }))
  const rest = series.slice(count)
  if (rest.length)
    visible.push({
      name: '',
      other: true,
      values: rest[0].points.map((_, i) =>
        rest.reduce((n, row) => n + row.points[i][metric], 0)
      ),
    })
  return visible
}
