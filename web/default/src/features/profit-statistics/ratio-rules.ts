import type { ChannelProfitRatio } from './types'

export function formatRatio(value: number | null | undefined) {
  if (value == null || !Number.isFinite(value)) return '-'
  const fixed = value.toFixed(2)
  return `${Number(fixed) === value ? fixed : value}x`
}

export type RatioOrder = 'default' | 'asc' | 'desc'

export function filterRatioRules(
  rows: ChannelProfitRatio[],
  query: string,
  order: RatioOrder
) {
  const terms = query.toLowerCase().trim().split(/\s+/).filter(Boolean)
  const matches = terms.length
    ? rows.filter((row) => {
        const id = String(row.channel_id)
        const text = [row.channel_name, row.model_name, row.group, row.remark]
          .join('\n')
          .toLowerCase()
        return terms.every((term) => {
          if (/^#\d+$/.test(term)) return id === term.slice(1)
          if (/^\d*\.?\d+[x×]$/.test(term))
            return row.upstream_ratio === Number(term.slice(0, -1))
          if (id === term || text.includes(term)) return true
          return (
            term.includes('.') &&
            (row.upstream_ratio === Number(term) ||
              formatRatio(row.upstream_ratio).startsWith(term))
          )
        })
      })
    : rows
  if (order === 'default') return matches
  const direction = order === 'asc' ? 1 : -1
  return [...matches].sort(
    (a, b) => direction * (a.upstream_ratio - b.upstream_ratio)
  )
}

// The model name is part of the scope. A channel default is not a conflict
// when merging a rule that explicitly names a model.
export function findRatioTarget(
  rows: ChannelProfitRatio[],
  source: ChannelProfitRatio
) {
  return rows.find(
    (row) =>
      !row.group &&
      row.channel_id === source.channel_id &&
      row.model_name === source.model_name
  )
}
