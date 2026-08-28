import { api } from '@/lib/api'
import { agentMutationConfig } from './api-config'

export { agentMutationConfig } from './api-config'

export interface PageData<T> {
  items: T[]
  total: number
  page: number
  page_size: number
}
export interface AgentProfile {
  id: number
  username: string
  display_name: string
  status: number
  quota: number
  used_quota: number
  group_ratios: Record<string, number>
  extra_groups?: string[]
  allowed_groups?: string[]
  customer_count: number
}
export interface AgentCustomer {
  id: number
  username: string
  display_name: string
  status: number
  quota: number
  used_quota: number
  group: string
  group_ratios: Record<string, number>
  created_at: number
}
export interface AgentLedger {
  id: number
  customer_user_id: number
  customer_username: string
  operation: string
  amount: number
  agent_before: number
  agent_after: number
  customer_before: number
  customer_after: number
  created_at: number
}
export interface AgentStatisticsRow {
  date: string
  username: string
  token_name: string
  model_name: string
  request_count: number
  prompt_tokens: number
  completion_tokens: number
  total_tokens: number
  quota: number
}
export interface AgentStatisticsSummary {
  quota: number
  request_count: number
  prompt_tokens: number
  completion_tokens: number
  total_tokens: number
}
export interface AgentStatisticsData extends PageData<AgentStatisticsRow> {
  summary: AgentStatisticsSummary
  period: string
  start_timestamp: number
  end_timestamp: number
}
interface ApiResponse<T = unknown> {
  success: boolean
  message?: string
  data?: T
}

const pageParams = (page: number, pageSize: number, keyword = '') =>
  new URLSearchParams({
    p: String(page),
    page_size: String(pageSize),
    ...(keyword ? { keyword } : {}),
  })

export async function getAgentProfile() {
  return (await api.get<ApiResponse<AgentProfile>>('/api/agent/profile')).data
}
export async function getAgentCustomers(
  page = 1,
  pageSize = 10,
  filters: { keyword?: string; status?: string; group?: string } = {}
) {
  const params = pageParams(page, pageSize, filters.keyword)
  if (filters.status) params.set('status', filters.status)
  if (filters.group) params.set('group', filters.group)
  return (
    await api.get<ApiResponse<PageData<AgentCustomer>>>(
      `/api/agent/customers?${params}`
    )
  ).data
}
export async function createAgentCustomer(data: {
  username: string
  password: string
  display_name?: string
  group?: string
  group_ratios?: Record<string, number>
}) {
  return (
    await api.post<ApiResponse<{ id: number }>>(
      '/api/agent/customers',
      data,
      agentMutationConfig
    )
  ).data
}
export async function updateAgentCustomer(
  id: number,
  data: Partial<{
    display_name: string
    password: string
    status: number
    group: string
    group_ratios: Record<string, number>
  }>
) {
  return (
    await api.put<ApiResponse>(
      `/api/agent/customers/${id}`,
      data,
      agentMutationConfig
    )
  ).data
}
export async function deleteAgentCustomer(id: number) {
  return (
    await api.delete<ApiResponse>(
      `/api/agent/customers/${id}`,
      agentMutationConfig
    )
  ).data
}
export async function transferAgentQuota(
  id: number,
  data: {
    amount: number
    operation: 'allocate' | 'reclaim' | 'override'
    request_key?: string
  }
) {
  return (
    await api.post<ApiResponse>(
      `/api/agent/customers/${id}/quota`,
      data,
      agentMutationConfig
    )
  ).data
}
export async function getAgentLedger(
  page = 1,
  pageSize = 10,
  filters: { keyword?: string; operation?: string } = {}
) {
  const params = pageParams(page, pageSize, filters.keyword)
  if (filters.operation) params.set('operation', filters.operation)
  return (
    await api.get<ApiResponse<PageData<AgentLedger>>>(
      `/api/agent/ledger?${params}`
    )
  ).data
}

export interface AgentQuotaData {
  user_id?: number
  username?: string
  token_id?: number
  token_name?: string
  model_name?: string
  created_at: number
  token_used?: number
  count?: number
  quota?: number
}

export async function getAgentDashboardData(params: {
  start_timestamp: number
  end_timestamp: number
  user_id?: number
}) {
  return (
    await api.get<ApiResponse<AgentQuotaData[]>>('/api/agent/data', { params })
  ).data
}

export async function getAgentTokenDashboardData(params: {
  start_timestamp: number
  end_timestamp: number
  user_id?: number
}) {
  return (
    await api.get<ApiResponse<AgentQuotaData[]>>('/api/agent/data/tokens', {
      params,
    })
  ).data
}
export async function getAgentStatistics(
  period = 'month',
  page = 1,
  pageSize = 20
) {
  const params = pageParams(page, pageSize)
  params.set('period', period)
  return (
    await api.get<ApiResponse<AgentStatisticsData>>(
      `/api/agent/statistics?${params}`
    )
  ).data
}

export type AgentSummary = AgentProfile
export interface AgentPricingGroup {
  name: string
  platform_ratio: number
  user_selectable: boolean
}
export async function getAgents(page = 1, pageSize = 10, keyword = '') {
  return (
    await api.get<ApiResponse<PageData<AgentSummary>>>(
      `/api/agent/admin/?${pageParams(page, pageSize, keyword)}`
    )
  ).data
}
export async function updateAgent(
  id: number,
  data: { group_ratios: Record<string, number>; extra_groups: string[] }
) {
  return (
    await api.put<ApiResponse>(
      `/api/agent/admin/${id}`,
      data,
      agentMutationConfig
    )
  ).data
}
export async function getAgentPricingGroups() {
  return (
    await api.get<ApiResponse<AgentPricingGroup[]>>('/api/agent/admin/groups')
  ).data
}

export async function getAdminAgentCustomers(
  agentId: number,
  page = 1,
  pageSize = 10,
  filters: { keyword?: string; status?: string; group?: string } = {}
) {
  const params = pageParams(page, pageSize, filters.keyword)
  if (filters.status) params.set('status', filters.status)
  if (filters.group) params.set('group', filters.group)
  return (
    await api.get<ApiResponse<PageData<AgentCustomer>>>(
      `/api/agent/admin/${agentId}/customers?${params}`
    )
  ).data
}

export async function updateAdminAgentCustomer(
  agentId: number,
  customerId: number,
  data: Partial<{
    display_name: string
    password: string
    status: number
    group: string
    group_ratios: Record<string, number>
  }>
) {
  return (
    await api.put<ApiResponse>(
      `/api/agent/admin/${agentId}/customers/${customerId}`,
      data,
      agentMutationConfig
    )
  ).data
}

export async function deleteAdminAgentCustomer(
  agentId: number,
  customerId: number
) {
  return (
    await api.delete<ApiResponse>(
      `/api/agent/admin/${agentId}/customers/${customerId}`,
      agentMutationConfig
    )
  ).data
}
