import assert from 'node:assert/strict'
import { test } from 'node:test'
import { yesterdayRange, getPeriodRange } from './report-period'

test('yesterday follows the local calendar across month, leap day and year boundaries', () => {
  for (const [now, prev] of [
    [new Date(2024, 2, 1, 15, 32), new Date(2024, 1, 29)],
    [new Date(2026, 0, 1), new Date(2025, 11, 31)],
    [new Date(2026, 2, 9, 11), new Date(2026, 2, 8)],
  ]) {
    const end = new Date(
      now.getFullYear(),
      now.getMonth(),
      now.getDate(),
      0,
      0,
      0,
      -1
    )
    assert.deepEqual(yesterdayRange(now), { start: prev, end })
    assert.deepEqual(getPeriodRange('yesterday', now), {
      start: prev.getTime() / 1000,
      end: Math.floor(end.getTime() / 1000),
    })
  }
})
