import assert from 'node:assert/strict'
import { test } from 'node:test'
import type { CostStatisticsRow } from '../types'
import {
  COST_EXPORT_HEADERS,
  getCellStyle,
  getColumnWidth,
  getCostExportRows,
  getCostExportTable,
} from './export-data'

const textRow = {
  date: '202612',
  type: 2,
  model_name: 'text',
  billing_mode: '按量倍率',
  video_has_reference: null,
  video_estimated_tokens: 0,
  video_tokens: 0,
  video_settlement_count: 0,
  group_ratio: 0.3,
  original_quota: 100,
  quota: 30,
  agent_id: 12,
  agent_cost_ratio: 0.25,
  agent_cost_quota: 25,
} as CostStatisticsRow

test('non-video bills omit all seven video columns without moving reconciliation data out of alignment', () => {
  const base = COST_EXPORT_HEADERS.slice(
    0,
    COST_EXPORT_HEADERS.indexOf('视频计费阶段')
  )
  assert.deepEqual(getCostExportTable([], false), [base])
  for (const [reconcile, admin] of [
    [false, false],
    [true, false],
    [true, true],
  ]) {
    const [headers, row] = getCostExportTable([textRow], reconcile, admin)
    const extra = reconcile ? ['合同倍率', '合同金额 ($)', '核算状态'] : []
    if (admin) extra.unshift('代理商 ID')
    assert.deepEqual(headers, [...base, ...extra])
    assert.equal(row.length, headers.length)
    assert.equal(row[headers.indexOf('原价 ($)')], 100 / 500000)
    if (reconcile) {
      assert.equal(row[headers.indexOf('合同倍率')], 0.25)
      assert.equal(row[headers.indexOf('合同金额 ($)')], 25 / 500000)
    }
  }
})

test('a video on the last page keeps the block for the whole export, including a zero-token refund', () => {
  const video = {
    ...textRow,
    billing_phase: 'refund',
    type: 6,
    video_has_reference: false,
    video_resolution: '720p',
  }
  const [headers, ...rows] = getCostExportTable(
    [...Array(100).fill(textRow), video],
    true,
    true
  )
  assert.deepEqual(headers.slice(0, COST_EXPORT_HEADERS.length), [
    ...COST_EXPORT_HEADERS,
  ])
  assert.ok(rows.every((row) => row.length === headers.length))
  const start = headers.indexOf('视频计费阶段')
  assert.ok(
    rows[0]
      .slice(start, start + 7)
      .every((value) => value == null || value === '')
  )
  assert.deepEqual(rows[100].slice(start, start + 7), [
    '失败退款',
    '720p',
    '无',
    0,
    0,
    0,
    null,
  ])
  assert.equal(rows[100][headers.indexOf('代理商 ID')], 12)
})

test('exports video settlement data without counting a task twice', () => {
  const row = {
    date: '202611',
    type: 2,
    model_name: 'seedance',
    token_name: 'customer-key',
    request_count: 0,
    billing_mode: '动态计费',
    billing_phase: 'settlement',
    video_resolution: '480p',
    video_has_reference: false,
    video_estimated_tokens: 0,
    video_tokens: 50638,
    video_settlement_count: 1,
    completion_tokens: 50638,
    output_unit_price: 23,
    group_ratio: 1,
    quota: 0,
  } as CostStatisticsRow
  const exported = getCostExportRows([row])[0]
  const fields = Object.fromEntries(
    COST_EXPORT_HEADERS.map((header, i) => [header, exported[i]])
  )
  assert.equal(fields['日期'], '2026-11')
  assert.equal(fields['请求数'], 0)
  assert.equal(fields['视频计费阶段'], '结算')
  assert.equal(fields['视频分辨率'], '480p')
  assert.equal(fields['参考视频'], '无')
  assert.equal(fields['预估视频 Token'], 0)
  assert.equal(fields['实际视频 Token'], 50638)
  assert.equal(fields['视频结算任务数'], 1)
  assert.equal(fields['视频单价 ($/1M)'], 23)
  const text = getCostExportRows([
    { ...row, video_has_reference: null, billing_phase: '' },
  ])[0]
  assert.equal(text[COST_EXPORT_HEADERS.indexOf('实际视频 Token')], null)
})

test('counts use integer styles and prices retain decimals when columns move', () => {
  for (const header of [
    '请求数',
    '提示词 Token',
    '输入 Token（不含缓存）',
    '补全 Token',
    '缓存读取 Token',
    '预估视频 Token',
    '实际视频 Token',
    '视频结算任务数',
  ]) {
    const index = COST_EXPORT_HEADERS.indexOf(
      header as (typeof COST_EXPORT_HEADERS)[number]
    )
    assert.equal(getCellStyle(1, index, 50638), 3, header)
  }
  const countIndex = COST_EXPORT_HEADERS.indexOf('补全 Token')
  assert.ok(
    getColumnWidth(
      [
        Array.from(COST_EXPORT_HEADERS),
        Array.from({ length: COST_EXPORT_HEADERS.length }, (_, i) =>
          i === countIndex ? 2147483647 : ''
        ),
      ],
      countIndex
    ) >= 16
  )
  assert.equal(
    getCellStyle(1, COST_EXPORT_HEADERS.indexOf('视频单价 ($/1M)'), 23.123456),
    4
  )
  assert.equal(
    getCellStyle(1, COST_EXPORT_HEADERS.indexOf('费用 ($)'), 0.000001),
    4
  )
  assert.equal(getCellStyle(0, countIndex, '补全 Token'), 1)
})

test('customer bill never exports wholesale fields even when a row has them', () => {
  const row = {
    date: '20261211',
    type: 2,
    model_name: 'model',
    group_ratio: 1.2,
    quota: 100,
    original_quota: 80,
    agent_id: 7,
    agent_cost_ratio: 0.6,
    agent_cost_quota: 50,
  } as CostStatisticsRow
  const [customerHeaders, customer] = getCostExportTable([row], false)
  assert.equal(customerHeaders.length, customer.length)
  assert.equal(customer[customerHeaders.indexOf('分组倍率')], 1.2)
  assert.equal(customerHeaders.includes('合同金额 ($)'), false)
  assert.equal(customer[customerHeaders.indexOf('原价 ($)')], 80 / 500000)
  assert.equal(customer[customerHeaders.indexOf('原价口径')], '快照')
  const [resellerHeaders, reseller] = getCostExportTable([row], true)
  assert.equal(resellerHeaders.includes('代理商 ID'), false)
  assert.equal(resellerHeaders.length, reseller.length)
  assert.equal(reseller[resellerHeaders.indexOf('合同倍率')], 0.6)
  const [adminHeaders, admin] = getCostExportTable([row], true, true)
  assert.equal(admin[adminHeaders.indexOf('合同倍率')], 0.6)
  assert.equal(admin[adminHeaders.indexOf('代理商 ID')], 7)
})

test('reconciliation differentiates zero amounts, pending tasks, own spending and unrelated users', () => {
  const [header, ...rows] = getCostExportTable(
    [
      { ...textRow, agent_cost_quota: 0 },
      { ...textRow, agent_pending: true, agent_cost_quota: undefined },
      { ...textRow, agent_own: true, agent_cost_quota: undefined },
      {
        ...textRow,
        agent_id: undefined,
        agent_cost_ratio: undefined,
        agent_cost_quota: undefined,
      },
    ],
    true,
    true
  )
  assert.deepEqual(
    rows.map((row) => row[header.indexOf('核算状态')]),
    ['已核算', '待核算', '代理商自用', '不适用']
  )
})
