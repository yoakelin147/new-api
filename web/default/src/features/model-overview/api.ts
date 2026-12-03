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
import { useQuery } from '@tanstack/react-query'
import { useAuthStore } from '@/stores/auth-store'
import { useNotificationStore } from '@/stores/notification-store'
import { api } from '@/lib/api'
import { isAdminRole, ROLE } from '@/lib/roles'
import type { PricingModel } from '@/features/pricing/types'

export function canViewModelOverview(role?: number) {
  return role === ROLE.SALES || isAdminRole(role)
}

export type ModelPrice = Pick<
  PricingModel,
  | 'quota_type'
  | 'model_ratio'
  | 'model_price'
  | 'completion_ratio'
  | 'cache_ratio'
  | 'create_cache_ratio'
  | 'image_ratio'
  | 'audio_ratio'
  | 'audio_completion_ratio'
  | 'billing_mode'
  | 'billing_expr'
> & { configured: boolean }

export type ModelRef = { model_name: string; video: boolean }
export type ModelQuote = ModelPrice & ModelRef & { enable_groups: string[] }

export type ResultsPage<T> = {
  page: number
  page_size: number
  total: number
  items: T[]
}

export type GroupCatalog = {
  page: ResultsPage<{
    name: string
    description: string
    ratio: number
    model_count: number
  }>
  group_count: number
  model_count: number
  min_ratio: number | null
  max_ratio: number | null
}

export type PriceChangeValue = { ratio?: number; price?: ModelPrice }

export type PriceChange = {
  id: number
  kind: 'model' | 'group'
  name: string
  created_at: number
  before: PriceChangeValue
  after: PriceChangeValue
}

export type ModelPerformance = {
  model_name: string
  requests: number
  samples: number
  rpm: number
  tps: number | null
  success_rate: number | null
  latency_ms: number | null
  ttft_ms: number | null
}

export type PerformanceKind = 'relay' | 'tasks'
export type PerformanceMetric = keyof Omit<
  ModelPerformance,
  'model_name' | 'samples'
>
export type PerformanceWindow = {
  start: number
  end: number
  available: boolean
}
export type PerformanceChart = PerformanceWindow & {
  page: ResultsPage<ModelPerformance>
  group_count: number
  model_count: number
}

export function useModelPerformanceDetail(
  model: string,
  kind: PerformanceKind,
  hours: number,
  group: string
) {
  const user = useAuthStore((state) => state.auth.user)
  return useQuery({
    queryKey: [
      'model-overview',
      user?.id,
      'performance-detail',
      model,
      kind,
      hours,
      group,
    ],
    queryFn: ({ signal }) =>
      fetchModelOverview<
        PerformanceWindow & { series: Array<ModelPerformance & { ts: number }> }
      >('performance/detail', signal, { model, kind, hours, group }),
    enabled: Boolean(model) && canViewModelOverview(user?.role),
    staleTime: 30_000,
    retry: false,
  })
}

async function fetchModelOverview<T>(
  path: string,
  signal: AbortSignal,
  params?: Record<string, string | number>
) {
  const response = await api.get<{ success: boolean; data: T }>(
    `/api/sales-models/${path}`,
    {
      signal,
      timeout: 12_000,
      params,
      disableDuplicate: true,
      skipBusinessError: true,
      skipErrorHandler: true,
    }
  )
  if (!response.data.success) throw new Error('Unable to load model overview')
  return response.data.data
}

export function useOverviewPage<T>(
  path: 'groups' | 'catalog' | 'performance' | 'changes',
  params: Record<string, string | number>,
  active: boolean
) {
  const user = useAuthStore((state) => state.auth.user)
  return useQuery({
    queryKey: ['model-overview', user?.id, path, params],
    queryFn: ({ signal }) => fetchModelOverview<T>(path, signal, params),
    enabled: active && canViewModelOverview(user?.role),
    placeholderData: (previous, previousQuery) => {
      const old = previousQuery?.queryKey[3] as typeof params | undefined
      if (
        old &&
        previousQuery?.queryKey[1] === user?.id &&
        Object.keys(params).every(
          (key) => key === 'p' || old[key] === params[key]
        )
      ) {
        return previous
      }
    },
    staleTime: 30_000,
    refetchInterval: active ? 60_000 : false,
    retry: false,
  })
}

export function useModelPriceChanges() {
  const user = useAuthStore((state) => state.auth.user)
  const userId = user?.id ?? 0
  const seen = useNotificationStore(
    (state) => state.lastReadPriceChange[userId] ?? 0
  )
  const markRead = useNotificationStore((state) => state.markPriceChangesRead)
  const changes = useQuery({
    queryKey: ['model-overview', userId, 'change-ids'],
    queryFn: ({ signal }) => fetchModelOverview<number[]>('change-ids', signal),
    enabled: canViewModelOverview(user?.role),
    staleTime: 60_000,
    refetchInterval: 60_000,
    retry: false,
  })
  const unread = changes.data?.filter((id) => id > seen).length ?? 0
  return {
    refreshChanges: changes.refetch,
    unread,
    seen,
    markRead: () => {
      if (changes.data?.length) markRead(userId, changes.data[0])
    },
  }
}
