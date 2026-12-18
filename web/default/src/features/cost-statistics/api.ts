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
import { api } from '@/lib/api'
import { fetchReport } from '@/features/export-history/api'
import type { ExportRecord, Source } from '@/features/export-history/storage'
import { buildQueryParams } from '@/features/usage-logs/lib/utils'
import type {
  CostFilterField,
  CostStatisticsFilters,
  CostStatisticsResponse,
  CostStatisticsSubject,
} from './types'

export async function getCostStatistics(params: {
  isAdmin: boolean
  page: number
  pageSize: number
  filters: CostStatisticsFilters
  subject?: CostStatisticsSubject
  exportAll?: boolean
}): Promise<CostStatisticsResponse> {
  const source = costSource(params.isAdmin, params.subject)
  const query = buildQueryParams({
    options: params.exportAll ? undefined : 1,
    p: params.page,
    page_size: params.pageSize,
    period: params.filters.period,
    granularity: params.filters.granularity ?? 'day',
    start_timestamp:
      params.filters.period === 'custom'
        ? params.filters.start_timestamp
        : undefined,
    end_timestamp:
      params.filters.period === 'custom'
        ? params.filters.end_timestamp
        : undefined,
    type: params.filters.type,
    model_name: params.filters.model?.trim(),
    token_name: params.filters.token?.trim(),
    group: params.filters.group?.trim(),
    username: params.isAdmin ? params.filters.username?.trim() : undefined,
    channel: params.isAdmin ? params.filters.channel?.trim() : undefined,
    agent_id:
      params.isAdmin && params.filters.agent_id
        ? Number(params.filters.agent_id)
        : undefined,
    user_id:
      params.subject?.startsWith('customer:') === true
        ? params.subject.slice('customer:'.length)
        : undefined,
    export: params.exportAll ? 'true' : undefined,
  })
  const response = await fetchReport<CostStatisticsResponse>(source, query)
  if (response.data) response.data.receipt = response.history.receipt
  return response
}

export function costSource(
  admin: boolean,
  subject?: CostStatisticsSubject
): Source {
  if (admin) return 'admin'
  if (subject === 'reconciliation') return 'reconciliation'
  if (subject && subject !== 'self') return 'managed'
  return 'self'
}

export async function repeatCostReport(record: ExportRecord) {
  const response = await fetchReport<CostStatisticsResponse>(
    record.source,
    record
  )
  if (response.data) response.data.receipt = response.history.receipt
  return response
}

export async function getAdminCostOptions(
  params: {
    field: CostFilterField
    q: string
    channel?: string
    agent_id?: string
  },
  signal: AbortSignal
) {
  const query = buildQueryParams(params)
  const res = await api.get<{
    success: boolean
    data?: { value: string; label: string }[]
  }>(`/api/cost_statistics/options?${query}`, { signal })
  return res.data.success ? (res.data.data ?? []) : []
}
