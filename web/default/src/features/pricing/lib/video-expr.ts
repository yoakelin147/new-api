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
import type { ParsedTier } from './billing-expr'

export type VideoVisualConfig = {
  no_video_name?: string
  has_video_name?: string
  usage_field: string
  reserved_tokens: string
  default_resolution: string
  request_resolution_field: string
  response_resolution_field: string
  reference_video_field: string
  prices: { resolution: string; no_video: string; has_video: string }[]
}

const fieldPath = /^[A-Za-z0-9_-]+(\.[A-Za-z0-9_-]+)*$/
const stringLiteral = '"(?:[^"\\\\]|\\\\.)*"'
const numberLiteral = '(?:\\d+(?:\\.\\d*)?|\\.\\d+)(?:[eE][+-]?\\d+)?'

export function generateVideoExpr(config: VideoVisualConfig): string {
  for (const name of [config.no_video_name, config.has_video_name]) {
    if (name !== undefined && (!name.trim() || name.trim().length > 80))
      return ''
  }
  if (
    config.no_video_name !== undefined &&
    config.has_video_name !== undefined &&
    config.no_video_name.trim().toLowerCase() ===
      config.has_video_name.trim().toLowerCase()
  )
    return ''
  const reserve = Number(config.reserved_tokens)
  if (
    !config.reserved_tokens.trim() ||
    !Number.isInteger(reserve) ||
    reserve < 0 ||
    reserve > 2147483647 ||
    !config.prices.length
  )
    return ''
  if (
    [
      config.usage_field,
      config.request_resolution_field,
      config.response_resolution_field,
      config.reference_video_field,
    ].some((path) => path && !fieldPath.test(path))
  )
    return ''
  const seen = new Set<string>()
  for (const row of config.prices) {
    if (
      !row.resolution ||
      row.resolution !== row.resolution.trim().toLowerCase() ||
      seen.has(row.resolution)
    )
      return ''
    seen.add(row.resolution)
    if (
      [row.no_video, row.has_video].some(
        (price) =>
          !price.trim() || !Number.isFinite(Number(price)) || Number(price) < 0
      )
    )
      return ''
  }
  if (!seen.has(config.default_resolution) && !seen.has('default')) return ''
  const rows = [
    ...config.prices.filter((row) => row.resolution !== 'default'),
    ...config.prices.filter((row) => row.resolution === 'default'),
  ]
  const body =
    rows
      .flatMap((row) =>
        [false, true].map((reference) => {
          const condition = `${row.resolution === 'default' ? '' : `video_resolution == ${JSON.stringify(row.resolution)} && `}video_has_reference == ${reference}`
          const label = videoTierLabel(config, row.resolution, reference)
          return `${condition} ? tier(${JSON.stringify(label)}, c * ${Number(reference ? row.has_video : row.no_video)}) : `
        })
      )
      .join('') + '-1'
  return `video(${JSON.stringify(config.usage_field)}, ${reserve}, ${JSON.stringify(config.request_resolution_field)}, ${JSON.stringify(config.response_resolution_field)}, ${JSON.stringify(config.reference_video_field)}, ${JSON.stringify(config.default_resolution)}, ${body})`
}

export function tryParseVideoExpr(
  expression: string
): VideoVisualConfig | null {
  try {
    let body = expression.trim().replace(/^v1:/, '')
    if (!body.startsWith('video(') || !body.endsWith(')')) return null
    body = body.slice(6, -1)
    const args: string[] = []
    let start = 0,
      depth = 0,
      quoted = false,
      escaped = false
    for (let i = 0; i < body.length; i++) {
      const char = body[i]
      if (quoted) {
        if (escaped) escaped = false
        else if (char === '\\') escaped = true
        else if (char === '"') quoted = false
        continue
      }
      if (char === '"') quoted = true
      else if (char === '(') depth++
      else if (char === ')') depth--
      else if (char === ',' && depth === 0) {
        args.push(body.slice(start, i).trim())
        start = i + 1
      }
    }
    args.push(body.slice(start).trim())
    if (args.length !== 7) return null
    const values = [0, 2, 3, 4, 5].map(
      (index) => JSON.parse(args[index]) as unknown
    )
    if (!values.every((value) => typeof value === 'string')) return null
    const config: VideoVisualConfig = {
      usage_field: String(values[0]),
      reserved_tokens: args[1],
      request_resolution_field: String(values[1]),
      response_resolution_field: String(values[2]),
      reference_video_field: String(values[3]),
      default_resolution: String(values[4]),
      prices: [],
    }
    const pattern = new RegExp(
      `^(?:video_resolution\\s*==\\s*(${stringLiteral})\\s*&&\\s*)?video_has_reference\\s*==\\s*(false|true)\\s*\\?\\s*tier\\(\\s*(${stringLiteral})\\s*,\\s*c\\s*\\*\\s*(${numberLiteral})\\s*\\)\\s*:\\s*`
    )
    let remaining = args[6]
    const flags = new Set<string>()
    const specNames = new Map<string, string | undefined>()
    while (remaining.trim() !== '-1') {
      const match = remaining.match(pattern)
      if (!match) return null
      const resolution = match[1] ? (JSON.parse(match[1]) as string) : 'default'
      const reference = match[2] === 'true',
        field = reference ? 'has_video' : 'no_video'
      const label = JSON.parse(match[3]) as string
      const prefix = `${resolution} / `
      const specName =
        label === `${resolution}_${field}`
          ? undefined
          : label.startsWith(prefix)
            ? label.slice(prefix.length)
            : null
      if (specName === null || flags.has(`${resolution}/${field}`)) return null
      if (specNames.has(field) && specNames.get(field) !== specName) return null
      specNames.set(field, specName)
      if (specName !== undefined) {
        if (reference) config.has_video_name = specName
        else config.no_video_name = specName
      }
      flags.add(`${resolution}/${field}`)
      let row = config.prices.find((row) => row.resolution === resolution)
      if (!row) {
        if (config.prices.some((row) => row.resolution === 'default'))
          return null
        row = { resolution, no_video: '', has_video: '' }
        config.prices.push(row)
      }
      row[field] = match[4]
      remaining = remaining.slice(match[0].length).trim()
    }
    return generateVideoExpr(config) ? config : null
  } catch {
    return null
  }
}

export function videoExprTiers(config: VideoVisualConfig): ParsedTier[] {
  return config.prices.flatMap((row) =>
    [false, true].map((reference) => ({
      label: videoTierLabel(config, row.resolution, reference),
      conditionText: `${row.resolution} / ${reference ? (config.has_video_name ?? 'has_video') : (config.no_video_name ?? 'no_video')}`,
      conditions: [],
      inputPrice: 0,
      outputPrice: Number(reference ? row.has_video : row.no_video),
      videoResolution: row.resolution,
      videoHasReference: reference,
    }))
  )
}

function videoTierLabel(
  config: VideoVisualConfig,
  resolution: string,
  reference: boolean
): string {
  const name = reference ? config.has_video_name : config.no_video_name
  return name === undefined
    ? `${resolution}_${reference ? 'has_video' : 'no_video'}`
    : `${resolution} / ${name.trim()}`
}

export function videoPriceDisplayRows(config: VideoVisualConfig) {
  const low = config.prices.find((row) => row.resolution === '480p')
  const medium = config.prices.find((row) => row.resolution === '720p')
  const merge =
    !!low &&
    !!medium &&
    Number(low.no_video) === Number(medium.no_video) &&
    Number(low.has_video) === Number(medium.has_video)
  let merged = false
  return config.prices.flatMap((row) => {
    if (merge && (row.resolution === '480p' || row.resolution === '720p')) {
      if (merged) return []
      merged = true
      return [
        {
          resolutions: ['480p', '720p'],
          noVideoPrice: Number(row.no_video),
          hasVideoPrice: Number(row.has_video),
        },
      ]
    }
    return [
      {
        resolutions: [row.resolution],
        noVideoPrice: Number(row.no_video),
        hasVideoPrice: Number(row.has_video),
      },
    ]
  })
}

export function videoExpressionTemplates() {
  // BytePlus USD/1M tokens, verified 2026-11-25: https://docs.byteplus.com/docs/en/modelark/model-pricing.md
  const quotes: Record<string, number[][]> = {
    'dreamina-seedance-2-0-260128': [
      [7, 4.3],
      [7, 4.3],
      [7.7, 4.7],
      [4, 2.4],
    ],
    'dreamina-seedance-2-0-fast-260128': [
      [5.6, 3.3],
      [5.6, 3.3],
    ],
    'dreamina-seedance-2-0-mini-260615': [
      [3.5, 2.1],
      [3.5, 2.1],
    ],
    'dreamina-seedance-2-5-260628': [
      [10.7, 6.4],
      [10.7, 6.4],
      [11.7, 7],
      [4.7, 2.9],
    ],
  }
  return Object.entries(quotes).map(([model, prices]) => ({
    key: model,
    label: model,
    expr: generateVideoExpr({
      usage_field: 'auto',
      reserved_tokens: '0',
      default_resolution: '720p',
      request_resolution_field: '',
      response_resolution_field: '',
      reference_video_field: '',
      prices: ['480p', '720p', '1080p', '4k']
        .slice(0, prices.length)
        .map((resolution, index) => ({
          resolution,
          no_video: String(prices[index][0]),
          has_video: String(prices[index][1]),
        })),
    }),
  }))
}
