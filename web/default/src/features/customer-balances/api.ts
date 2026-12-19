import { api } from '@/lib/api'

export type BalanceFilter = 'all' | 'exhausted' | 'low' | 'healthy'
export type BalanceRow = {
  customer_ref: string
  custom_threshold: number | null
  username: string
  display_name: string
  agent_name?: string
  role: number
  status: number
  quota: number
}

type BalancePage = {
  items: BalanceRow[]
  page: number
  page_size: number
  total: number
  threshold: number
  platform_threshold: number
  sales_threshold: number | null
  counts: Record<BalanceFilter, number>
}

export async function fetchBalances(
  params: {
    p: number
    page_size: number
    keyword: string
    kind: string
    balance: BalanceFilter
    order: 'asc' | 'desc'
  },
  signal: AbortSignal
) {
  const { data } = await api.get<{ success: boolean; data: BalancePage }>(
    '/api/user/managed/balances',
    { params, signal, timeout: 12000, skipBusinessError: true }
  )
  if (!data.success || !data.data)
    throw new Error('Customer balances unavailable')
  return data.data
}

export async function saveBalanceThreshold(
  row: BalanceRow | undefined,
  threshold: number | null
) {
  const { data } = await api.put<{ success: boolean; message?: string }>(
    '/api/user/managed/balances/threshold',
    {
      ...(row === undefined
        ? { scope: 'default' }
        : { scope: 'customer', customer_ref: row.customer_ref }),
      ...(threshold === null ? { reset: true } : { threshold }),
    },
    { timeout: 12000, skipBusinessError: true }
  )
  return data
}
