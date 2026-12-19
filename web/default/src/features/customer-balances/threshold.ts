import {
  formatQuotaWithCurrency,
  isCurrencyDisplayEnabled,
} from '@/lib/currency'
import { parseQuotaFromDollars, quotaUnitsToDollars } from '@/lib/format'

export function formatThreshold(quota: number) {
  return formatQuotaWithCurrency(quota, {
    digitsLarge: 8,
    digitsSmall: 8,
    abbreviate: false,
  })
}

// Keep small settings such as $0.002 intact when opening the editor again.
export function thresholdInput(quota: number) {
  return String(Number(quotaUnitsToDollars(quota).toPrecision(15)))
}

export function parseThreshold(value: string) {
  const amount = Number(value)
  if (
    !value.trim() ||
    !Number.isFinite(amount) ||
    amount < 0 ||
    (!isCurrencyDisplayEnabled() && !Number.isInteger(amount))
  )
    return undefined
  const quota = parseQuotaFromDollars(amount)
  if (
    !Number.isSafeInteger(quota) ||
    quota > 2147483647 ||
    (amount > 0 && quota === 0)
  )
    return undefined
  return quota
}
