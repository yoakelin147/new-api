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
import type { XlsxCell } from '@/features/export-history/cell-style'
import type { ProfitCostStatus, ProfitStatisticsRow } from './types'

function exportCostStatusLabel(status: ProfitCostStatus) {
  switch (status) {
    case 'configured':
      return '已配置'
    case 'estimated':
      return '估算'
    default:
      return '未配置'
  }
}

const PROFIT_EXPORT_HEADERS = [
  '日期',
  '用户名',
  '分组',
  '渠道',
  '模型',
  '请求数',
  '提示词 Token',
  '补全 Token',
  '总 Token',
  '客户倍率',
  '上游倍率',
  '客户消费',
  '折前原价',
  '上游成本',
  '利润',
  '利润率',
  '成本状态',
] as const

function roundExportNumber(value: number | null | undefined, digits: number) {
  if (value == null || !Number.isFinite(value)) return null
  return Number(value.toFixed(digits))
}

export function getProfitExportRows(rows: ProfitStatisticsRow[]): XlsxCell[][] {
  return [
    Array.from(PROFIT_EXPORT_HEADERS),
    ...rows.map((row) => [
      row.date,
      row.username || '',
      row.group || '',
      row.channel_name
        ? `#${row.channel_id} ${row.channel_name}`
        : `#${row.channel_id}`,
      row.model_name || '',
      row.request_count || 0,
      row.prompt_tokens || 0,
      row.completion_tokens || 0,
      row.total_tokens || 0,
      row.customer_ratio,
      row.upstream_ratio,
      roundExportNumber(row.customer_amount, 4),
      roundExportNumber(row.original_amount, 4),
      roundExportNumber(row.upstream_cost, 4),
      roundExportNumber(row.profit, 4),
      roundExportNumber(
        row.profit_rate == null ? null : row.profit_rate * 100,
        2
      ),
      exportCostStatusLabel(row.cost_status),
    ]),
  ]
}
