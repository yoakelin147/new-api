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
import { getCurrencyDisplay } from '@/lib/currency'
import {
  getCellStyle as costStyle,
  type XlsxCell,
} from '@/features/export-history/cell-style'
import type { CostStatisticsRow } from '../types'

export {
  getColumnWidth,
  type XlsxCell,
} from '@/features/export-history/cell-style'
export function getCellStyle(
  row: number,
  column: number,
  value: XlsxCell,
  headers: readonly XlsxCell[] = COST_EXPORT_HEADERS
) {
  return costStyle(row, column, value, headers)
}

export function costBillQuotaUsd(units: number): number {
  return units / getCurrencyDisplay().config.quotaPerUnit
}

const BASE_HEADERS = [
  '日期',
  '类型',
  '模型',
  '令牌',
  'API Key（脱敏）',
  '分组',
  '用户',
  '请求数',
  '计费模式',
  '匹配阶梯',
  '提示词 Token',
  '输入 Token（不含缓存）',
  '提示词单价 ($/1M)',
  '补全 Token',
  '补全单价 ($/1M)',
  '缓存读取 Token',
  '缓存读取单价 ($/1M)',
  '缓存写入（通用/5m）Token',
  '缓存写入（通用/5m）单价 ($/1M)',
  '缓存写入1h Token',
  '缓存写入1h单价 ($/1M)',
  '固定单价 ($/次)',
  '分组倍率',
  '费用 ($)',
  '原价 ($)',
  '原价口径',
] as const

export const COST_EXPORT_HEADERS = [
  ...BASE_HEADERS,
  '视频计费阶段',
  '视频分辨率',
  '参考视频',
  '预估视频 Token',
  '实际视频 Token',
  '视频结算任务数',
  '视频单价 ($/1M)',
] as const

const phaseLabels: Record<string, string> = {
  precharge: '预扣',
  settlement: '结算',
  refund: '失败退款',
  unresolved: '待核对',
}

// The API sets a boolean for video rows (including false for text-to-video), null otherwise.
function isVideoRow(row: CostStatisticsRow): boolean {
  return (
    row.video_has_reference != null ||
    row.billing_mode === 'video_token' ||
    row.billing_mode === '视频Token计费'
  )
}

const RECONCILIATION_EXPORT_HEADERS = ['合同倍率', '合同金额 ($)', '核算状态']

export function getCostExportTable(
  rows: CostStatisticsRow[],
  includeReconciliation: boolean,
  showAgentId = false
): XlsxCell[][] {
  const includeVideo = rows.some(isVideoRow)
  const headers: string[] = [
    ...(includeVideo ? COST_EXPORT_HEADERS : BASE_HEADERS),
  ]
  if (includeReconciliation && showAgentId) headers.push('代理商 ID')
  if (includeReconciliation) headers.push(...RECONCILIATION_EXPORT_HEADERS)
  const values = getCostExportRows(rows, includeVideo)
  if (includeReconciliation) {
    values.forEach((cells, index) => {
      const row = rows[index]
      if (showAgentId) cells.push(row.agent_id ?? null)
      let status = '不适用'
      if (row.agent_pending) status = '待核算'
      else if (row.agent_own) status = '代理商自用'
      else if (row.agent_cost_quota != null) status = '已核算'
      else if (row.agent_cost_ratio != null) status = '待核算'
      cells.push(
        row.agent_cost_ratio ?? null,
        row.agent_cost_quota == null
          ? null
          : costBillQuotaUsd(row.agent_cost_quota),
        status
      )
    })
  }
  return [headers, ...values]
}

function formatExportDateValue(date: string) {
  if (/^\d{6}$/.test(date)) {
    return `${date.slice(0, 4)}-${date.slice(4, 6)}`
  }
  if (/^\d{8}$/.test(date)) {
    return `${date.slice(0, 4)}-${date.slice(4, 6)}-${date.slice(6, 8)}`
  }
  return date
}

function getExportTypeLabel(type: number) {
  return type === 6 ? '退款' : '消耗'
}

function nullableNumber(value: number | null | undefined) {
  if (value == null || !Number.isFinite(value) || value === 0) return null
  return value
}

function nullablePositiveNumber(value: number | null | undefined) {
  if (value == null || !Number.isFinite(value) || value <= 0) return null
  return value
}

function getCostUsd(row: CostStatisticsRow) {
  return costBillQuotaUsd(row.quota || 0)
}

function getOriginalCostUsd(row: CostStatisticsRow) {
  if (row.original_quota != null) return costBillQuotaUsd(row.original_quota)
  const cost = getCostUsd(row)
  if (!row.group_ratio) return cost
  return cost / row.group_ratio
}

export function getCostExportRows(
  rows: CostStatisticsRow[],
  includeVideo = true
): XlsxCell[][] {
  return rows.map((row) => {
    const cells: XlsxCell[] = [
      formatExportDateValue(row.date),
      getExportTypeLabel(row.type),
      row.model_name || '',
      row.token_name || '',
      row.token_key_masked || '',
      row.group || '',
      row.username || '',
      row.request_count || 0,
      row.billing_mode || (row.model_price > 0 ? '按次计费' : '按量倍率'),
      row.matched_tier || '',
      row.prompt_tokens || 0,
      row.input_tokens || 0,
      nullableNumber(row.input_unit_price),
      row.completion_tokens || 0,
      nullableNumber(row.output_unit_price),
      row.cache_tokens || 0,
      nullableNumber(row.cache_read_unit_price),
      row.cache_write_5m_tokens || 0,
      nullableNumber(row.cache_write_unit_price),
      row.cache_write_1h_tokens || 0,
      nullableNumber(row.cache_write_1h_unit_price),
      nullablePositiveNumber(row.model_price),
      Number.isFinite(row.group_ratio) ? row.group_ratio : null,
      getCostUsd(row),
      getOriginalCostUsd(row),
      row.original_estimated || row.original_quota == null
        ? '按倍率折算'
        : '快照',
    ]
    if (!includeVideo) return cells
    if (isVideoRow(row)) {
      const phase = row.billing_phase || ''
      const referenceLabel = row.video_has_reference ? '有' : '无'
      cells.push(
        phaseLabels[phase] || phase,
        row.video_resolution || '',
        row.video_has_reference == null ? '' : referenceLabel,
        row.video_estimated_tokens || 0,
        row.video_tokens || 0,
        row.video_settlement_count || 0,
        nullableNumber(row.output_unit_price)
      )
    } else {
      cells.push('', '', '', null, null, null, null)
    }
    return cells
  })
}
