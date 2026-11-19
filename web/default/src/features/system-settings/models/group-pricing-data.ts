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
export type PricingGroup = {
  name: string
  ratio: string
  selectable: boolean
  description: string
}

export function groupChoiceNames(
  pricing: string[],
  legacy: string[],
  value: string
) {
  const custom =
    pricing.includes(value) || legacy.includes(value) ? value : value.trim()
  return [...new Set([...pricing, ...legacy, ...(custom ? [custom] : [])])]
}

export function groupJsonKeys(raw: string): string[] {
  const keys: string[] = []
  let depth = 0
  for (let i = 0; i < raw.length; i++) {
    if (raw[i] === '{' || raw[i] === '[') depth++
    else if (raw[i] === '}' || raw[i] === ']') depth--
    else if (raw[i] === '"') {
      const start = i++
      while (i < raw.length && raw[i] !== '"') {
        if (raw[i] === '\\') i++
        i++
      }
      let next = i + 1
      while (/\s/.test(raw[next] || '') && next < raw.length) next++
      if (depth === 1 && raw[next] === ':')
        keys.push(JSON.parse(raw.slice(start, i + 1)))
    }
  }
  return keys
}

export function formatGroupJson(raw: string, pretty = true) {
  let object: Record<string, unknown>
  try {
    object = JSON.parse(raw.trim() || '{}') as Record<string, unknown>
  } catch {
    return raw
  }
  if (!object || Array.isArray(object) || typeof object !== 'object')
    return JSON.stringify(object, null, pretty ? 2 : undefined)
  const entries = groupJsonKeys(raw).map(
    (key) =>
      `${pretty ? '  ' : ''}${JSON.stringify(key)}:${pretty ? ' ' : ''}${JSON.stringify(object[key])}`
  )
  return pretty && entries.length
    ? `{\n${entries.join(',\n')}\n}`
    : `{${entries.join(',')}}`
}

export function readPricingGroups(
  ratios: string,
  usable: string
): PricingGroup[] {
  const ratioMap = JSON.parse(ratios.trim() || '{}') as Record<string, unknown>
  const usableMap = JSON.parse(usable.trim() || '{}') as Record<string, unknown>
  if (
    !ratioMap ||
    !usableMap ||
    Array.isArray(ratioMap) ||
    Array.isArray(usableMap) ||
    typeof ratioMap !== 'object' ||
    typeof usableMap !== 'object'
  )
    throw new Error('Invalid group configuration')
  const ordered = [
    ...new Set([...groupJsonKeys(ratios), ...groupJsonKeys(usable)]),
  ]
  return ordered.map((name) => {
    const ratio = Object.hasOwn(ratioMap, name) ? Number(ratioMap[name]) : 1
    if (
      (Object.hasOwn(ratioMap, name) && typeof ratioMap[name] !== 'number') ||
      !Number.isFinite(ratio) ||
      ratio < 0 ||
      (Object.hasOwn(usableMap, name) && typeof usableMap[name] !== 'string')
    )
      throw new Error('Invalid group configuration')
    return {
      name,
      ratio: String(ratio),
      selectable: Object.hasOwn(usableMap, name),
      description: String(usableMap[name] ?? ''),
    }
  })
}

export function readRegisteredPricingGroups(ratios: string, usable: string) {
  const registered = new Set(groupJsonKeys(ratios))
  return readPricingGroups(ratios, usable).filter((group) =>
    registered.has(group.name)
  )
}

export function serializePricingGroups(rows: PricingGroup[]) {
  const names = new Set<string>()
  for (const row of rows) {
    if (
      !row.name.trim() ||
      names.has(row.name) ||
      !row.ratio.trim() ||
      !Number.isFinite(Number(row.ratio)) ||
      Number(row.ratio) < 0
    )
      throw new Error('Invalid group configuration')
    names.add(row.name)
  }
  return {
    GroupRatio: `{\n${rows.map((row) => `  ${JSON.stringify(row.name)}: ${Number(row.ratio)}`).join(',\n')}\n}`,
    UserUsableGroups: `{\n${rows
      .filter((row) => row.selectable)
      .map(
        (row) =>
          `  ${JSON.stringify(row.name)}: ${JSON.stringify(row.description)}`
      )
      .join(',\n')}\n}`,
  }
}

export function movePricingGroup(
  rows: PricingGroup[],
  source: string,
  target: string
) {
  const from = rows.findIndex((row) => row.name === source)
  const to = rows.findIndex((row) => row.name === target)
  if (from < 0 || to < 0 || from === to) return rows
  const next = [...rows]
  const [row] = next.splice(from, 1)
  next.splice(to, 0, row)
  return next
}

export function applyGroupChanges(
  rows: PricingGroup[],
  names: Set<string>,
  changes: Partial<Omit<PricingGroup, 'name'>>
) {
  return rows.map((row) => (names.has(row.name) ? { ...row, ...changes } : row))
}
