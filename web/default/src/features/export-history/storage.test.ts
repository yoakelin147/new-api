import assert from 'node:assert/strict'
import { test } from 'node:test'
import {
  applyChange,
  updateHistory,
  recordSchema,
  type ExportRecord,
} from './storage'

const now = Date.now()
const record: ExportRecord = {
  id: 'sample-1',
  module: 'billing',
  source: 'reconciliation',
  kind: 'platform_reconciliation',
  createdAt: now,
  rowCount: 12,
  size: 14200,
  start: 100,
  end: 120,
  granularity: 'day',
  type: 'all',
  receipt: 'a'.repeat(96),
}

test('history is metadata only, validates sources and discards non-schema fields', () => {
  assert.deepEqual(
    recordSchema.parse({
      ...record,
      content: 'blob',
      username: 'secret',
      token: 'key',
      filters: { group: 'private' },
      agent_cost_ratio: 0.45,
    }),
    record
  )
  for (const override of [
    { source: '../admin' },
    { receipt: 'x\nnew: header' },
    { end: 1 },
    { size: -12 },
    { kind: '../file' },
    { module: 'logs' },
  ]) {
    assert.equal(
      recordSchema.safeParse({ ...record, ...override }).success,
      false
    )
  }
})
test('history expires entries, caps all modules per account, and clears only the active module', () => {
  const all = Array.from({ length: 60 }, (_, i) => ({
    ...record,
    id: `sample-${i}`,
    createdAt: now - i,
  }))
  const profit: ExportRecord = {
    ...record,
    source: 'profit',
    module: 'profit',
    kind: 'profit_statistics',
    id: 'sample-profit',
  }
  const list = applyChange(all, { add: profit }, now)
  assert.equal(list.length, 50)
  assert.deepEqual(list[0], profit)
  assert.deepEqual(applyChange(list, { clear: 'billing' }, now), [profit])
  assert.equal(
    applyChange(list, { remove: profit.id, module: 'profit' }, now).length,
    49
  )
  assert.deepEqual(applyChange(list, undefined, now + 30 * 86400_000), [])
  assert.deepEqual(applyChange([null, {}, 'bad', record], undefined, now), [
    record,
  ])
})
test('missing IndexedDB only retains metadata for the current page, isolated by account and role', async () => {
  const out = await updateHistory('1:6', { add: record })
  assert.equal(out.temporary, true)
  assert.deepEqual(out.records, [record])
  for (const other of ['2:6', '1:5'])
    assert.deepEqual((await updateHistory(other)).records, [])
  assert.deepEqual(
    (await updateHistory('1:6', { clear: 'billing' })).records,
    []
  )
})
