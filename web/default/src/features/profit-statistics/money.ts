import type { CurrencyConfig } from '@/stores/system-config-store'
import { getBillingDisplayMeta } from '@/lib/currency'

// The API already returns USD. Keep the same rate and rounding for the page
// and numeric spreadsheet cells, including refunds and missing channel costs.
export function profitMoney(config?: CurrencyConfig) {
  const meta = getBillingDisplayMeta(config)
  const valid = Number.isFinite(meta.exchangeRate) && meta.exchangeRate > 0
  const rate = valid ? meta.exchangeRate : 1
  const symbol = valid ? meta.symbol : '$'
  const code = valid
    ? meta.kind === 'custom'
      ? symbol
      : meta.currencyCode
    : 'USD'
  const amount = (usd: number | null | undefined) => {
    if (usd == null) return null
    const value = usd * rate
    return Number.isFinite(value) ? Number(value.toFixed(4)) : null
  }
  const format = (usd: number | null | undefined) => {
    const value = amount(usd)
    return value == null ? '-' : `${symbol}${value.toFixed(4)}`
  }
  return { code, amount, format }
}
