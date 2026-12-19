import assert from 'node:assert/strict'
import { afterEach, describe, test } from 'node:test'
import {
  DEFAULT_CURRENCY_CONFIG,
  useSystemConfigStore,
  type CurrencyConfig,
} from '@/stores/system-config-store'
import { formatThreshold, parseThreshold, thresholdInput } from './threshold'

describe('sales low balance thresholds', () => {
  const original = useSystemConfigStore.getState().config
  function setTestCurrency(currency: Partial<CurrencyConfig>) {
    useSystemConfigStore.setState({
      config: {
        ...original,
        currency: { ...DEFAULT_CURRENCY_CONFIG, ...currency },
      },
    })
  }

  afterEach(() => useSystemConfigStore.setState({ config: original }))

  test('the same stored quota opens in the wallet currency without rounding it away', () => {
    setTestCurrency({ quotaDisplayType: 'USD' })
    assert.equal(parseThreshold('0.002'), 1000)
    assert.equal(thresholdInput(1000), '0.002')
    assert.equal(formatThreshold(1000), '$0.002')
    setTestCurrency({ quotaDisplayType: 'CNY', usdExchangeRate: 7.2 })
    assert.equal(thresholdInput(1000), '0.0144')
    assert.equal(parseThreshold('43.2'), 3000000)
    for (const quota of [0, 1, 1000, 3000000, 2147483647]) {
      assert.equal(parseThreshold(thresholdInput(quota)), quota)
    }
  })

  test('zero is explicit, invalid or unrepresentable amounts do not turn into zero', () => {
    setTestCurrency({ quotaDisplayType: 'USD' })
    assert.equal(parseThreshold('0'), 0)
    for (const value of [
      '',
      '  ',
      '-1',
      'NaN',
      'Infinity',
      '0.0000001',
      '4295',
    ]) {
      assert.equal(parseThreshold(value), undefined, value)
    }
  })

  test('only the raw token mode requires an integer, regardless of the currency symbol', () => {
    setTestCurrency({ quotaDisplayType: 'TOKENS' })
    assert.equal(parseThreshold('0.5'), undefined)
    assert.equal(parseThreshold('2147483647'), 2147483647)
    assert.equal(parseThreshold('2147483648'), undefined)
    setTestCurrency({
      quotaDisplayType: 'CUSTOM',
      customCurrencySymbol: 'Tokens',
      customCurrencyExchangeRate: 2.5,
    })
    assert.equal(parseThreshold('0.5'), 100000)
    assert.equal(thresholdInput(100000), '0.5')
  })
})
