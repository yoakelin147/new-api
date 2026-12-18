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
import { t } from 'i18next'
import { formatTimestampToDate } from '@/lib/format'
import { buildWorkbook } from '@/features/export-history/workbook'
import type { UsageLog } from '../data/schema'
import type { LogOtherData } from '../types'
import { renderAuditContent } from './format'

type XlsxCell = string | number | null
type QuotaFormatter = (quota: number) => string

const HEADERS = [
  '时间',
  '类型',
  '用户',
  '令牌',
  '模型',
  '分组',
  '请求 ID',
  '上游请求 ID',
  '输入 Token',
  '输出 Token',
  '总 Token',
  '缓存 Token',
  '耗时（秒）',
  '首 Token 耗时（秒）',
  '流式',
  '扣费',
  '计费模式',
  '匹配阶梯',
  '流状态',
  '详情',
] as const

const LOG_TYPE_LABELS: Record<number, string> = {
  0: '未知',
  1: '充值',
  2: '消耗',
  3: '管理',
  4: '系统',
  5: '错误',
  6: '退款',
  7: '登录',
}

function parseOther(value: string): LogOtherData | null {
  if (!value) return null
  try {
    return JSON.parse(value) as LogOtherData
  } catch {
    return null
  }
}

function getCacheTokens(other: LogOtherData | null): number {
  return (
    (other?.cache_tokens || 0) +
    (other?.cache_creation_tokens || 0) +
    (other?.cache_creation_tokens_5m || 0) +
    (other?.cache_creation_tokens_1h || 0)
  )
}

function getBillingMode(other: LogOtherData | null): string {
  if (other?.billing_mode === 'video_token') return '视频Token计费'
  if (other?.billing_mode === 'tiered_expr') return '动态计费'
  if ((other?.model_price || 0) > 0) return '按次计费'
  return '按量倍率'
}

function getStreamStatus(log: UsageLog, other: LogOtherData | null): string {
  if (!log.is_stream) return ''
  const status = other?.stream_status
  if (!status) return '完成'
  if (status.status === 'error') {
    return status.end_reason ? `错误：${status.end_reason}` : '错误'
  }
  return status.status || '完成'
}

function getRows(logs: UsageLog[], formatQuota: QuotaFormatter): XlsxCell[][] {
  return logs.map((log) => {
    const other = parseOther(log.other)
    return [
      formatTimestampToDate(log.created_at),
      LOG_TYPE_LABELS[log.type] || '未知',
      log.username,
      log.token_name,
      log.model_name,
      log.group,
      log.request_id,
      log.upstream_request_id,
      log.prompt_tokens,
      log.completion_tokens,
      log.prompt_tokens + log.completion_tokens,
      getCacheTokens(other),
      log.use_time,
      other?.frt || null,
      log.is_stream ? '是' : '否',
      formatQuota(log.quota),
      getBillingMode(other),
      other?.matched_tier || '',
      getStreamStatus(log, other),
      (log.type === 3 || log.type === 7
        ? renderAuditContent(other, t, log.content)
        : null) ?? log.content,
    ]
  })
}

export function usageLogSheet(logs: UsageLog[], formatQuota: QuotaFormatter) {
  return [Array.from(HEADERS), ...getRows(logs, formatQuota)]
}
export function buildUsageLogsXlsx(
  logs: UsageLog[],
  formatQuota: QuotaFormatter
): Uint8Array {
  return buildWorkbook({ kind: 'logs', rows: usageLogSheet(logs, formatQuota) })
}
