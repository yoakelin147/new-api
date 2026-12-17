import { useQuery } from '@tanstack/react-query'
import { useAuthStore } from '@/stores/auth-store'
import { request } from './api'
import type { Dimension, UsageReport } from './usage-data'

export type Period = 7 | 14 | 30

export function useAgentUsage(
  dimension: Dimension,
  days: Period,
  customer = ''
) {
  const agent = useAuthStore((state) => state.auth.user?.id)
  return useQuery({
    queryKey: ['reseller', agent, 'dashboard', dimension, days, customer],
    queryFn: ({ signal }) => {
      const query = new URLSearchParams({ dimension, days: String(days) })
      if (customer) query.set('user_id', customer)
      return request<UsageReport>(
        'get',
        `/api/agents/dashboard?${query}`,
        undefined,
        signal
      )
    },
    staleTime: 60_000,
    retry: 1,
  })
}
