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
