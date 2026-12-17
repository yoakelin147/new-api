import assert from 'node:assert/strict'
import { test } from 'node:test'
import {
  summarize,
  usageRates,
  distribution,
  type UsageReport,
  type UsagePoint,
} from './usage-data'

const point = (quota: number): UsagePoint => ({
  quota,
  requests: 2,
  tokens: 30,
  output: 12,
  seconds: 4,
  errors: 1,
})
const report: UsageReport = {
  dates: ['01', '02', '03'],
  starts: [0, 86400, 172800],
  as_of: 216000,
  error_logging: true,
  partial: false,
  today: [],
  yesterday: [],
  series: [
    { name: 'a', points: [point(100), point(20), point(-10)] },
    { name: 'b', points: [point(10), point(10), point(3)] },
  ],
}

test('uses local day boundaries, subtracts refunds, and weights time by elapsed minutes', () => {
  const data = summarize(report, 2)
  assert.deepEqual(data.dates, ['02', '03'])
  assert.deepEqual(
    data.daily.map((p) => p.quota),
    [30, -7]
  )
  assert.equal(data.total.quota, 23)
  assert.equal(data.minutes, 2160)
  assert.equal(data.total.requests, 8)
  assert.equal(data.series[0].name, 'b')
  assert.deepEqual(usageRates(data.total, true), {
    success: 2 / 3,
    latency: 2,
    throughput: 3,
  })
  assert.equal(usageRates(data.total, false).success, null)
})

test('no invented activity for an empty organization', () => {
  const data = summarize({ ...report, series: [] }, 3)
  assert.deepEqual(
    data.daily.map((p) => p.quota),
    [0, 0, 0]
  )
  assert.deepEqual(usageRates(data.total, true), {
    success: null,
    latency: null,
    throughput: null,
  })
})

test('large charts bound the number of colors and retain every daily total', () => {
  const series = Array.from({ length: 21 }, (_, i) => ({
    name: String(i),
    points: [point(i), point(i + 1), point(i + 2)],
    other: i === 20,
  }))
  const data = summarize({ ...report, series }, 3)
  const chart = distribution(data.series, 'quota')
  assert.equal(chart.length, 7)
  assert.equal(chart.at(-1)?.other, true)
  for (const [i, day] of data.daily.entries())
    assert.equal(
      chart.reduce((sum, x) => sum + x.values[i], 0),
      day.quota
    )
})
