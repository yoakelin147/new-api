import assert from 'node:assert/strict'
import { test } from 'node:test'
import { collectGroupRates, countConfiguredRates } from './group-rates'

test('saves edits across pages, preserves zero, and omits inherited rates', () => {
  const groups = Array.from(
    { length: 20 },
    (_, i) => [`group-${i}`, 0] as const
  )
  const drafts: Record<string, string> = {
    'group-0': '0.4',
    'group-19': '0',
    'group-10': '',
    revoked: '1',
  }
  assert.deepEqual(
    collectGroupRates(
      groups,
      (name, min) => ({ value: drafts[name] ?? '', min }),
      (name) => name
    ),
    {
      'group-0': 0.4,
      'group-19': 0,
    }
  )
})

test('checks rates on hidden pages before saving', () => {
  for (const value of ['0.29', '1001', 'Infinity', 'abc']) {
    assert.throws(
      () =>
        collectGroupRates(
          [['last-page', 0.3]],
          (_, min) => ({ value, min }),
          (name) => name
        ),
      /last-page/
    )
  }
})

test('coverage counts only explicit personal rates on currently authorized groups', () => {
  const groups = {
    default: { cost: 0 },
    codex: { cost: 0.3 },
    vip: { cost: 0.3 },
  }
  assert.equal(countConfiguredRates(groups), 0)
  assert.equal(
    countConfiguredRates(groups, {
      default: 0,
      codex: 0.3,
      revoked: 2,
      constructor: 1,
    }),
    2
  )
  assert.equal(countConfiguredRates({}, { default: 1 }), 0)
})
