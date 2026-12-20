import assert from 'node:assert/strict'
import { test } from 'node:test'
import { buildPreviewRows, createInitialLaneState } from './model-pricing-core'
import {
  buildModelSnapshots,
  getPriceDetail,
  getPriceSummary,
} from './model-pricing-snapshots'
import {
  cnyPrice,
  usdFromCnyPrice,
  displayModelPrice,
  formatPriceDraft,
  formatPricingNumber,
} from './pricing-format'

test('CNY inputs convert to decimal USD drafts, including zero and sub-cent prices', () => {
  for (const [cny, rate, usd] of [
    ['21.6', 7.2, '3'],
    ['2.1', 7, '0.3'],
    ['0.000000072', 7.2, '0.00000001'],
    ['0', 7, '0'],
    ['', 7, ''],
    ['15.11', 1, '15.11'],
  ] as const) {
    assert.equal(usdFromCnyPrice(cny, rate), usd)
    assert.equal(cnyPrice(usd, rate), cny)
  }
  assert.equal(usdFromCnyPrice('.7', 7), '0.1')
  assert.equal(
    formatPricingNumber(Number(usdFromCnyPrice('0.000000000007', 7)) / 2),
    '0.0000000000005'
  )
  assert.equal(cnyPrice(0.142857142858, 7), '1')
  assert.equal(displayModelPrice('0.01', 7.2), '¥0.072')
  assert.equal(displayModelPrice('0.01'), '$0.01')
  for (const invalid of [
    '-2',
    '.',
    'NaN',
    '1e9',
    '0..3',
    ' ',
    '9'.repeat(400),
  ]) {
    assert.equal(usdFromCnyPrice(invalid, 7), null)
  }
  for (const rate of [0, -1, Infinity, NaN]) {
    assert.equal(usdFromCnyPrice('2', rate), null)
    assert.equal(displayModelPrice('3', rate), '$3')
  }
})

test('reopening a CNY token price with repeating USD decimals preserves dependent prices', () => {
  for (const rate of [7, 7.2, 7.126]) {
    const price = (value: string) => Number(usdFromCnyPrice(value, rate))
    assert.equal(formatPriceDraft(price('15') / price('3')), '5')
    for (const input of ['1', '0.1', '0.001']) {
      const config = {
        name: 'test',
        ratio: formatPriceDraft(price(input) / 2),
        completionRatio: formatPriceDraft(price('10') / price(input)),
        audioRatio: formatPriceDraft(price('0.03') / price(input)),
        audioCompletionRatio: formatPriceDraft(price('6.99') / price('0.03')),
      }
      const lanes = createInitialLaneState(config)
      assert.equal(cnyPrice(lanes.promptPrice, rate), input)
      assert.equal(cnyPrice(lanes.prices.completion, rate), '10')
      assert.equal(cnyPrice(lanes.prices.audioInput, rate), '0.03')
      assert.equal(cnyPrice(lanes.prices.audioOutput, rate), '6.99')
    }
  }
})

test('upstream prices and ratios stay in USD while summaries and previews follow the display rate', () => {
  const expr = 'tier("base", p * 3 + c * 15)'
  const rows = buildModelSnapshots({
    modelPrice: '{"fixed":0.01}',
    modelRatio: '{"text":1.5}',
    completionRatio: '{"text":5}',
    cacheRatio: '{"text":0.1}',
    createCacheRatio: '{"text":1.25}',
    imageRatio: '{"text":0.5}',
    audioRatio: '{"text":2}',
    audioCompletionRatio: '{"text":3}',
    billingMode: '{"tiered":"tiered_expr"}',
    billingExpr: JSON.stringify({ tiered: expr }),
  })
  const [fixed, text, tiered] = rows
  const initial = structuredClone(rows)
  const t = (key: string) => key
  const state = createInitialLaneState(text)
  const preview = (row: typeof text, rate?: number) =>
    buildPreviewRows(
      row,
      row.billingMode,
      row.billingExpr || '',
      '',
      state.promptPrice,
      state.prices,
      state.enabled,
      t,
      rate
    ).map((r) => r.value)
  assert.equal(getPriceSummary(fixed, t, 7), '¥0.07 / request')
  assert.equal(getPriceSummary(text, t, 7), 'Input ¥21 · 6 extras')
  assert.equal(getPriceDetail(text, t, 7), 'Output ¥105 · Cache ¥2.1')
  assert.deepEqual(preview(text, 7.2), [
    '¥21.6',
    '¥108',
    '¥2.16',
    '¥27',
    '¥10.8',
    '¥43.2',
    '¥129.6',
  ])
  assert.deepEqual(preview(tiered, 7), ['tiered_expr', expr])
  assert.deepEqual(preview(fixed, 7), ['¥0.07'])
  assert.deepEqual(preview(fixed), ['$0.01'])
  assert.deepEqual(preview(text), [
    '$3',
    '$15',
    '$0.3',
    '$3.75',
    '$1.5',
    '$6',
    '$18',
  ])
  assert.deepEqual(rows, initial)
})
