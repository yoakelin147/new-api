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
import type {
  QuotaDataItem,
  TokenCacheHitGroupStatItem,
  TokenCacheHitStatItem,
  TokenCacheHitTrendItem,
  UptimeGroupResult,
} from './types'

// ============================================================================
// Dashboard APIs
// ============================================================================

// ----------------------------------------------------------------------------
// Quota & Usage Data
// ----------------------------------------------------------------------------

// Get user quota data within a time range
// Admin users get all users' data by default (matching classic frontend behavior)
export async function getUserQuotaDates(
  params: {
    start_timestamp: number
    end_timestamp: number
    default_time?: string
    username?: string
    user_id?: number | string
  },
  scope: 'self' | 'admin' | 'managed' = 'self'
) {
  const endpoint =
    scope === 'admin'
      ? '/api/data'
      : scope === 'managed'
        ? '/api/data/managed'
        : '/api/data/self'
  const res = await api.get<{ success: boolean; data: QuotaDataItem[] }>(
    endpoint,
    { params }
  )
  return res.data
}

// ----------------------------------------------------------------------------
// System Monitoring
// ----------------------------------------------------------------------------

export async function getUserQuotaDataByUsers(params: {
  start_timestamp: number
  end_timestamp: number
}) {
  const res = await api.get<{ success: boolean; data: QuotaDataItem[] }>(
    '/api/data/users',
    { params }
  )
  return res.data
}

export async function getUserQuotaDataByChannels(params: {
  start_timestamp: number
  end_timestamp: number
}) {
  const res = await api.get<{ success: boolean; data: QuotaDataItem[] }>(
    '/api/data/channels',
    { params }
  )
  return res.data
}

export async function getTokenCacheHitStats(params: {
  start_timestamp: number
  end_timestamp: number
  model_name?: string
  channel_id?: number
  time_granularity?: string
}) {
  const res = await api.get<{
    success: boolean
    data: TokenCacheHitStatItem[]
    message?: string
  }>('/api/data/token_cache_hits', { params })
  return res.data
}

export async function getTokenCacheHitGroupStats(params: {
  start_timestamp: number
  end_timestamp: number
  model_name?: string
  channel_id?: number
  time_granularity?: string
}) {
  const res = await api.get<{
    success: boolean
    data: TokenCacheHitGroupStatItem[]
    message?: string
  }>('/api/data/token_cache_hits/groups', { params })
  return res.data
}

export async function getTokenCacheHitTrendStats(params: {
  start_timestamp: number
  end_timestamp: number
  model_name?: string
  channel_id?: number
  time_granularity?: string
  trend_group?: 'model' | 'channel' | 'model_channel' | 'model_group'
}) {
  const res = await api.get<{
    success: boolean
    data: TokenCacheHitTrendItem[]
    message?: string
  }>('/api/data/token_cache_hits/trend', { params })
  return res.data
}

export async function getUserQuotaDataByTokens(params: {
  start_timestamp: number
  end_timestamp: number
}) {
  const res = await api.get<{ success: boolean; data: QuotaDataItem[] }>(
    '/api/data/tokens/self',
    { params }
  )
  return res.data
}

export async function getUserQuotaDataByUserTokens(params: {
  start_timestamp: number
  end_timestamp: number
  user_id?: number
}) {
  const res = await api.get<{ success: boolean; data: QuotaDataItem[] }>(
    '/api/data/tokens/users',
    { params }
  )
  return res.data
}

// Get uptime monitoring status for all services
export async function getUptimeStatus() {
  const res = await api.get<{ success: boolean; data: UptimeGroupResult[] }>(
    '/api/uptime/status'
  )
  return res.data
}
