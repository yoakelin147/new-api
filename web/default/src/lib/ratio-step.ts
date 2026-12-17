type RatioBounds = { min?: number; max?: number; inherited?: number }

// Step the last written decimal digit, keeping trailing zeros across repeated clicks.
export function stepRatio(
  current: string,
  direction: 1 | -1,
  { min = 0, max = Infinity, inherited }: RatioBounds = {}
): string {
  const raw = current || String(inherited ?? 0)
  const value = Number(raw)
  if (!Number.isFinite(value)) return current
  if ((value === min && direction < 0) || (value === max && direction > 0)) {
    return current
  }

  const [base, exponent = '0'] = raw.toLowerCase().split('e')
  const decimals = (base.split('.')[1]?.length ?? 0) - Number(exponent)
  // Bound work even for pasted exponents outside the useful range of a JS number.
  if (!/^[-+]?\d*\.?\d+$/.test(base) || Math.abs(decimals) > 324) return current
  const scaled =
    BigInt(base.replace('.', '')) * 10n ** BigInt(Math.max(0, -decimals))
  const next = scaled + BigInt(direction)
  if (next < 0n) return String(min)
  let result = String(next)
  if (decimals > 0) {
    const digits = result.padStart(decimals + 1, '0')
    result = `${digits.slice(0, -decimals)}.${digits.slice(-decimals)}`
  }
  if (Number(result) < min) return String(min)
  if (Number(result) > max) return String(max)
  return result
}
