import assert from 'node:assert/strict'
import { test } from 'node:test'
import { stepRatio } from './ratio-step'

test('ratio steps follow the last displayed decimal without binary drift', () => {
  for (const [current, up, down] of [
    ['2', '3', '1'],
    ['0.3', '0.4', '0.2'],
    ['0.35', '0.36', '0.34'],
    ['0.30', '0.31', '0.29'],
    ['0.009', '0.010', '0.008'],
    ['0.99', '1.00', '0.98'],
    ['1.00', '1.01', '0.99'],
    ['1e-7', '0.0000002', '0.0000000'],
  ]) {
    assert.equal(stepRatio(current, 1), up, current)
    assert.equal(stepRatio(current, -1), down, current)
  }
})

test('empty overrides step from their inherited rate and do not become explicit at the floor', () => {
  const bounds = { min: 0.3, max: 1000, inherited: 0.55 }
  assert.equal(stepRatio('', 1, bounds), '0.56')
  assert.equal(stepRatio('', -1, bounds), '0.54')
  assert.equal(stepRatio('', -1, { ...bounds, inherited: 0.3 }), '')
  assert.equal(stepRatio('0.4', -1, { min: 0.35 }), '0.35')
  assert.equal(stepRatio('0.4', 1, { min: 0.35 }), '0.5')
  assert.equal(stepRatio('1000', 1, bounds), '1000')
  assert.equal(stepRatio('0', -1), '0')
})
