import { createContext, useContext, useMemo, useState } from 'react'
import { useSystemConfigStore } from '@/stores/system-config-store'

type PricingUnit = 'CNY' | 'USD'

// A page-local preference, not the wallet currency or a saved pricing option.
export function usePricingCurrencyState() {
  const exchangeRate = useSystemConfigStore(({ config: { currency } }) =>
    currency.quotaDisplayType === 'CNY' &&
    Number.isFinite(currency.usdExchangeRate) &&
    currency.usdExchangeRate > 0
      ? currency.usdExchangeRate
      : undefined
  )
  const [unit, setUnit] = useState<PricingUnit>('CNY')
  return useMemo(
    () => ({
      exchangeRate,
      cnyRate: unit === 'CNY' ? exchangeRate : undefined,
      setUnit,
    }),
    [exchangeRate, unit]
  )
}

export const PricingCurrencyContext = createContext<
  ReturnType<typeof usePricingCurrencyState>
>({
  exchangeRate: undefined,
  cnyRate: undefined,
  setUnit: () => {},
})

export function usePricingCurrency() {
  return useContext(PricingCurrencyContext)
}
