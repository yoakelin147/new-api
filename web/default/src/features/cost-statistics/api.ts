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
import { buildQueryParams } from '@/features/usage-logs/lib/utils'
import type {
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
  let endpoint = '/api/cost_statistics/self'
  if (params.isAdmin) {
    endpoint = '/api/cost_statistics/'
  } else if (params.subject === 'reconciliation') {
    endpoint = '/api/agents/reconciliation'
  } else if (params.subject && params.subject !== 'self') {
    endpoint = '/api/cost_statistics/managed'
  }
  const query = buildQueryParams({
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
  const res = await api.get(`${endpoint}?${query}`, { skipBusinessError: true })
  return res.data
}
