import assert from 'node:assert/strict'
import { test } from 'node:test'
import { buildWorkbook } from '../export-history/workbook'
import { getProfitExportRows } from './export-data'
import { filterRatioRules, formatRatio, findRatioTarget } from './ratio-rules'
import type { ChannelProfitRatio, ProfitStatisticsRow } from './types'

const base: ChannelProfitRatio = {
  id: 1,
  revision: 'sample',
  channel_id: 20,
  channel_name: 'ww-GLM',
  model_name: '',
  group: '',
  upstream_ratio: 0.5,
  enabled: true,
  remark: '',
  created_at: 0,
  updated_at: 0,
}
const override = {
  ...base,
  id: 2,
  group: 'VIP',
  model_name: 'GLM-4.5',
  upstream_ratio: 0.035,
  remark: '华东折扣',
}
const other = { ...base, id: 3, channel_id: 201, upstream_ratio: 0.55 }
const rules = [base, override, other]

test('channel, model, group and remark can be combined across all rules', () => {
  assert.deepEqual(filterRatioRules(rules, '  #20  ', 'default'), [
    base,
    override,
  ])
  assert.deepEqual(filterRatioRules(rules, '201', 'default'), [other])
  assert.deepEqual(
    filterRatioRules(rules, ' WW-glm　4.5  vip 华东 ', 'default'),
    [override]
  )
  assert.deepEqual(filterRatioRules(rules, '#201 vip', 'default'), [])
  assert.deepEqual(filterRatioRules(rules, '  ', 'default'), rules)
})

test('ratio search supports decimal prefixes, trailing zeros and exact multipliers', () => {
  assert.deepEqual(filterRatioRules(rules, '0.5', 'default'), [base, other])
  assert.deepEqual(filterRatioRules(rules, '0.5x', 'default'), [base])
  assert.deepEqual(filterRatioRules(rules, '0.0350', 'default'), [override])
  assert.deepEqual(filterRatioRules(rules, '#20 0.035×', 'default'), [override])
})

test('sorting operates on numeric values without changing the cached order', () => {
  const high = { ...other, upstream_ratio: 10 }
  const data = [high, base, override]
  assert.deepEqual(filterRatioRules(data, '', 'asc'), [override, base, high])
  assert.deepEqual(filterRatioRules(data, '#20', 'desc'), [base, override])
  assert.deepEqual(data, [high, base, override])
})

test('small ratios, zero and missing values remain distinct on screen and in Excel', () => {
  assert.deepEqual([0.035, 0.000125, 0.5, 0, null].map(formatRatio), [
    '0.035x',
    '0.000125x',
    '0.50x',
    '0.00x',
    '-',
  ])
  const row: ProfitStatisticsRow = {
    ...override,
    date: '2026-12-18',
    username: 'buyer',
    request_count: 1,
    prompt_tokens: 1,
    completion_tokens: 1,
    total_tokens: 2,
    customer_ratio: 0.12345,
    customer_amount: 1,
    original_amount: 1,
    upstream_cost: 0.035,
    profit: 0.965,
    profit_rate: 0.965,
    cost_status: 'configured',
    missing_ratio_count: 0,
  }
  const rows = getProfitExportRows([
    row,
    { ...row, customer_ratio: 0, upstream_ratio: null },
    { ...row, request_count: 63, customer_ratio: 0.9, upstream_ratio: null },
    { ...row, customer_ratio: 0.9000000001, upstream_ratio: 0.00125 },
  ])
  assert.equal(formatRatio(0.9), '0.90x')
  assert.equal(formatRatio(0.9000000001), '0.9000000001x')
  assert.deepEqual(
    rows.slice(1).map((r) => r.slice(9, 11)),
    [
      [0.12345, 0.035],
      [0, null],
      [0.9, null],
      [0.9000000001, 0.00125],
    ]
  )
  const sheet = new TextDecoder().decode(
    buildWorkbook({ kind: 'profit', rows })
  )
  assert.match(sheet, /<c r="K2" s="5"><v>0\.035<\/v>/)
  assert.match(sheet, /<c r="J4" s="5"><v>0\.9<\/v>/)
  assert.match(sheet, /<c r="J5" s="5"><v>0\.9000000001<\/v>/)
  assert.match(sheet, /numFmtId="166" formatCode="0\.00#+"/)
})

test('a merge conflicts only with the same channel and exact model across all pages', () => {
  const target = { ...override, group: '', id: 75, enabled: false }
  const unrelated = [
    { ...target, channel_id: 2 },
    { ...target, id: 60, group: 'OTHER' },
    ...rules,
  ]
  assert.equal(findRatioTarget(unrelated, override), undefined)
  assert.equal(findRatioTarget([...unrelated, target], override), target)
  assert.equal(findRatioTarget(rules, { ...override, model_name: '' }), base)
})
