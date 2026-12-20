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
const DISPLAY_DECIMALS = 12
const SNAP_DECIMALS = 8
const SNAP_EPSILON = 1e-12

function toNumberOrNull(value: unknown): number | null {
  if (
    value === '' ||
    value === null ||
    value === undefined ||
    value === false
  ) {
    return null
  }

  const num = Number(value)
  return Number.isFinite(num) ? num : null
}

function roundToDecimals(value: number, decimals: number): number {
  const factor = 10 ** decimals
  return Math.round(value * factor) / factor
}

function snapFloatDrift(
  value: number,
  tolerance = Math.max(SNAP_EPSILON, Math.abs(value) * Number.EPSILON * 8)
): number {
  for (let decimals = 0; decimals <= SNAP_DECIMALS; decimals += 1) {
    const rounded = roundToDecimals(value, decimals)
    if (Math.abs(value - rounded) <= tolerance) {
      return rounded
    }
  }

  return value
}

export function formatPricingNumber(value: unknown): string {
  const num = toNumberOrNull(value)
  if (num === null) return ''

  const normalized = snapFloatDrift(num)
  if (normalized === 0 && num !== 0) return priceDecimal.format(num)
  return Number.parseFloat(normalized.toFixed(DISPLAY_DECIMALS)).toString()
}

// Model price drafts accept decimal strings only. Avoid scientific notation
// for small prices and floating point tails such as 0.3 * 7.
const priceDecimal = new Intl.NumberFormat('en-US', {
  useGrouping: false,
  maximumSignificantDigits: 15,
})

// Preserve significant digits through chained ratios (e.g. prompt → audio
// input → audio output). Never derive the USD base from a rounded CNY label.
export function formatPriceDraft(value: number): string {
  if (!Number.isFinite(value)) return ''
  // Two separately converted prices can produce 4.99999999999999 instead of 5.
  const normalized = snapFloatDrift(value, Math.abs(value) * 1e-14)
  return priceDecimal.format(normalized)
}

export function cnyPrice(usd: string | number, rate: number): string {
  if (usd === '' || !Number.isFinite(rate) || rate <= 0) return ''
  const value = Number(usd) * rate
  if (!Number.isFinite(value)) return ''
  // Also support ratios already saved by the 12-decimal editor.
  const rounded = roundToDecimals(value, SNAP_DECIMALS)
  return priceDecimal.format(
    rounded !== 0 && Math.abs(rounded - value) <= rate * SNAP_EPSILON
      ? rounded
      : value
  )
}

export function usdFromCnyPrice(cny: string, rate: number): string | null {
  if (!Number.isFinite(rate) || rate <= 0) return null
  if (cny === '') return ''
  if (!/^(?:\d+\.?\d*|\.\d+)$/.test(cny)) return null
  const usd = Number(cny) / rate
  if (!Number.isFinite(usd) || (usd === 0 && /[1-9]/.test(cny))) return null
  return formatPriceDraft(usd)
}

export function displayModelPrice(usd: string, rate?: number) {
  const cny = rate ? cnyPrice(usd, rate) : ''
  return cny ? `¥${cny}` : `$${usd}`
}
