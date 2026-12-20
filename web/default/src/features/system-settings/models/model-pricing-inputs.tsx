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
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { cn } from '@/lib/utils'
import {
  InputGroup,
  InputGroupAddon,
  InputGroupInput,
} from '@/components/ui/input-group'
import { ToggleGroup, ToggleGroupItem } from '@/components/ui/toggle-group'
import {
  SettingsControlGroup,
  SettingsSwitchField,
} from '../components/settings-form-layout'
import { numericDraftRegex } from './model-pricing-core'
import { usePricingCurrency } from './pricing-currency'
import { cnyPrice, usdFromCnyPrice } from './pricing-format'

export function PricingCurrencySwitch() {
  const { t } = useTranslation()
  const { exchangeRate, cnyRate, setUnit } = usePricingCurrency()
  if (!exchangeRate) return null
  return (
    <div className='text-muted-foreground mr-auto flex flex-wrap items-center gap-x-3 gap-y-1 text-xs'>
      <ToggleGroup
        aria-label={t('Price unit')}
        size='sm'
        spacing={1}
        className='bg-muted rounded-full p-0.5'
        value={[cnyRate ? 'CNY' : 'USD']}
        onValueChange={([unit]) => {
          if (unit === 'CNY' || unit === 'USD') setUnit(unit)
        }}
      >
        {(['CNY', 'USD'] as const).map((unit) => (
          <ToggleGroupItem
            key={unit}
            type='button'
            value={unit}
            className='aria-pressed:bg-background aria-pressed:text-foreground rounded-full px-3 aria-pressed:shadow-sm'
          >
            {unit === 'CNY' ? t('¥ CNY') : t('$ USD')}
          </ToggleGroupItem>
        ))}
      </ToggleGroup>
      <span className='whitespace-nowrap tabular-nums'>
        1 USD = {exchangeRate} CNY
      </span>
      <span>{t('Prices are saved and synced in USD.')}</span>
    </div>
  )
}

// Only user edits flow back to the USD model. Changing the display unit,
// focusing, and blurring a field must not reserialize an upstream price.
export function PriceInput(props: {
  label: string
  perRequest?: boolean
  compact?: boolean
  value: string | number
  placeholder?: string
  disabled?: boolean
  onChange: (usd: string) => void
}) {
  const { t } = useTranslation()
  const { cnyRate } = usePricingCurrency()
  const [draft, setDraft] = useState<{ text: string; rate?: number } | null>(
    null
  )
  const currency = cnyRate ? 'CNY' : 'USD'
  const symbol = cnyRate ? '¥' : '$'
  const display = (usd: string | number) =>
    cnyRate ? cnyPrice(usd, cnyRate) : String(usd)
  return (
    <InputGroup>
      <InputGroupAddon>{symbol}</InputGroupAddon>
      <InputGroupInput
        aria-label={`${props.label} (${currency})`}
        className='tabular-nums'
        inputMode='decimal'
        disabled={props.disabled}
        value={
          draft && draft.rate === cnyRate ? draft.text : display(props.value)
        }
        placeholder={props.placeholder ? display(props.placeholder) : undefined}
        onFocus={(event) => {
          if (event.currentTarget.value === '0') event.currentTarget.select()
        }}
        onBlur={() => setDraft(null)}
        onChange={(event) => {
          const text = event.target.value
          if (!numericDraftRegex.test(text)) return
          if (
            text === '.' ||
            (text === '' && typeof props.value === 'number')
          ) {
            setDraft({ text, rate: cnyRate })
            return
          }
          const usd = cnyRate ? usdFromCnyPrice(text, cnyRate) : text
          if (usd == null || !Number.isFinite(Number(usd))) return
          setDraft({ text, rate: cnyRate })
          props.onChange(usd)
        }}
      />
      {!props.compact && (
        <InputGroupAddon align='inline-end'>
          {props.perRequest ? t('per request') : '/1M'}
        </InputGroupAddon>
      )}
    </InputGroup>
  )
}

export function PriceLane(props: {
  title: string
  description: string
  placeholder: string
  value: string
  enabled: boolean
  disabled?: boolean
  onEnabledChange: (checked: boolean) => void
  onChange: (value: string) => void
}) {
  const { t } = useTranslation()
  const effectiveDisabled = props.disabled || !props.enabled
  const { cnyRate } = usePricingCurrency()

  return (
    <SettingsControlGroup
      className={cn('space-y-3', effectiveDisabled && 'opacity-75')}
      data-disabled={effectiveDisabled || undefined}
    >
      <SettingsSwitchField
        checked={props.enabled}
        disabled={props.disabled}
        onCheckedChange={props.onEnabledChange}
        label={props.title}
        description={props.description}
        aria-label={props.title}
      />
      <PriceInput
        label={props.title}
        value={props.value}
        placeholder={props.placeholder}
        disabled={effectiveDisabled}
        onChange={props.onChange}
      />
      <p className='text-muted-foreground text-xs'>
        {props.enabled
          ? cnyRate
            ? t('Price per 1M tokens.')
            : t('USD price per 1M tokens.')
          : t('Disabled lanes are omitted on save.')}
      </p>
    </SettingsControlGroup>
  )
}
