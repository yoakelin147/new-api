/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import { useTranslation } from 'react-i18next'
import { formatBillingCurrencyFromUSD } from '@/lib/currency'
import { DynamicPricingBreakdown } from '@/features/pricing/components/dynamic-pricing-breakdown'
import { VideoPricingTable } from '@/features/pricing/components/video-pricing-table'
import { splitBillingExprAndRequestRules } from '@/features/pricing/lib/billing-expr'
import { calculateTokenPrice } from '@/features/pricing/lib/price'
import { tryParseVideoExpr } from '@/features/pricing/lib/video-expr'
import type { PriceType, PricingModel } from '@/features/pricing/types'
import type { ModelPrice, PriceChangeValue } from './api'

const tokenPrices = [
  ['Input', 'input'],
  ['Output', 'output'],
  ['Cache Read', 'cache', 'cache_ratio'],
  ['Cache write', 'create_cache', 'create_cache_ratio'],
  ['Image input', 'image', 'image_ratio'],
  ['Audio input', 'audio_input', 'audio_ratio'],
  ['Audio output', 'audio_output', 'audio_completion_ratio'],
] as const satisfies readonly (readonly [
  string,
  PriceType,
  (keyof ModelPrice)?,
])[]

export function BasePrice({
  name,
  price,
  compact = false,
}: {
  name: string
  price: ModelPrice
  compact?: boolean
}) {
  const { t } = useTranslation()
  if (!price.configured) return <span>{t('Price not configured')}</span>
  const model: PricingModel = {
    ...price,
    id: 0,
    model_name: name,
    enable_groups: [],
  }
  if (price.billing_mode === 'tiered_expr' && price.billing_expr) {
    const { billingExpr, requestRuleExpr } = splitBillingExprAndRequestRules(
      price.billing_expr
    )
    const video = tryParseVideoExpr(billingExpr)
    if (compact)
      return <span>{t(video ? 'Video pricing' : 'Dynamic Pricing')}</span>
    return video ? (
      <div className='space-y-3'>
        <VideoPricingTable config={video} options={{ tokenUnit: 'M' }} />
        {requestRuleExpr && (
          <DynamicPricingBreakdown
            modelName={name}
            billingExpr={price.billing_expr}
          />
        )}
      </div>
    ) : (
      <DynamicPricingBreakdown
        modelName={name}
        billingExpr={price.billing_expr}
      />
    )
  }
  if (price.quota_type === 1)
    return (
      <span>
        {formatBillingCurrencyFromUSD(model.model_price)} {t('per request')}
      </span>
    )
  return (
    <dl className='flex flex-wrap gap-x-4 gap-y-1 tabular-nums'>
      {(compact ? tokenPrices.slice(0, 2) : tokenPrices).map(
        ([label, type, field]) =>
          (field == null ||
            (price[field] != null &&
              (type !== 'audio_output' || price.audio_ratio != null))) && (
            <div key={type} className='flex items-baseline gap-1.5'>
              <dt className='text-muted-foreground'>{t(label)}</dt>
              <dd className='font-medium'>
                {formatBillingCurrencyFromUSD(
                  calculateTokenPrice(model, type, 1),
                  { digitsLarge: 4, digitsSmall: 6, abbreviate: false }
                )}
              </dd>
            </div>
          )
      )}
      <div className='text-muted-foreground'>/ {t('1M tokens')}</div>
    </dl>
  )
}

export function ChangedPrice({
  name,
  value,
  compact,
}: {
  name: string
  value: PriceChangeValue
  compact?: boolean
}) {
  if (value.ratio != null) return <span>{value.ratio}×</span>
  return value.price ? (
    <BasePrice name={name} price={value.price} compact={compact} />
  ) : (
    <span>—</span>
  )
}
