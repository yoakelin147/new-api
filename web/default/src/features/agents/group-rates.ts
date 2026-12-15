export function collectGroupRates<T>(
  groups: readonly (readonly [string, T])[],
  inputFor: (
    name: string,
    group: T
  ) => { value: string; min: number } | undefined,
  invalidRate: (name: string) => string
): Record<string, number> {
  return Object.fromEntries(
    groups.flatMap(([name, group]) => {
      const input = inputFor(name, group)
      if (!input || input.value.trim() === '') return []
      const rate = Number(input.value)
      if (!Number.isFinite(rate) || rate < input.min || rate > 1000) {
        throw new Error(invalidRate(name))
      }
      return [[name, rate]]
    })
  )
}

export function countConfiguredRates(
  groups: Record<string, unknown>,
  rates?: Record<string, number>
): number {
  return Object.keys(rates ?? {}).filter((name) => Object.hasOwn(groups, name))
    .length
}
