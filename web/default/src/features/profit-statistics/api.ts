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
import type { ExportRecord } from '@/features/export-history/storage'
import { buildQueryParams } from '@/features/usage-logs/lib/utils'
import type {
  RatioChange,
  ChannelProfitRatioInput,
  ChannelProfitRatioResponse,
  ChannelProfitRatiosResponse,
  ProfitStatisticsFilters,
  ProfitStatisticsResponse,
} from './types'

export async function getProfitStatistics(params: {
  page: number
  pageSize: number
  filters: ProfitStatisticsFilters
  exportAll?: boolean
  replay?: ExportRecord
}): Promise<ProfitStatisticsResponse> {
  const query = buildQueryParams({
    p: params.page,
    page_size: params.pageSize,
    period: params.filters.period,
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
    group: params.filters.group?.trim(),
    username: params.filters.username?.trim(),
    channel: params.filters.channel?.trim(),
    export: params.exportAll ? 'true' : undefined,
  })
  const response = await fetchReport<ProfitStatisticsResponse>(
    'profit',
    params.replay ?? query
  )
  if (response.data) response.data.receipt = response.history.receipt
  return response
}

export async function getChannelProfitRatios(): Promise<ChannelProfitRatiosResponse> {
  const res = await api.get('/api/profit_statistics/ratios')
  return res.data
}

export async function saveChannelProfitRatio(
  data: ChannelProfitRatioInput
): Promise<ChannelProfitRatioResponse> {
  const res = await api.post('/api/profit_statistics/ratios', data, {
    skipBusinessError: true,
  })
  return res.data
}

export async function changeRatioRule(
  change: RatioChange
): Promise<{ success: boolean; message?: string }> {
  const url = '/api/profit_statistics/ratios/' + change.source.id
  const revision = change.source.revision
  const res =
    change.kind === 'delete'
      ? await api.delete(url, { params: { revision }, skipBusinessError: true })
      : await api.post(
          url + '/merge',
          {
            revision,
            target_revision: change.target?.revision ?? '',
            keep: change.keep,
          },
          { skipBusinessError: true }
        )
  return res.data
}
