import { isAxiosError } from 'axios'
import { t } from 'i18next'
import { toast } from 'sonner'
import { api } from '@/lib/api'

export async function request<T>(
  method: 'get' | 'post' | 'put' | 'patch' | 'delete',
  url: string,
  data?: unknown,
  signal?: AbortSignal
) {
  try {
    const result = await api.request<{
      success: boolean
      data: T
      message?: string
    }>({
      method,
      url,
      data,
      signal,
      skipBusinessError: true,
      skipErrorHandler: method !== 'get',
    })
    if (!result.data.success)
      throw new Error(result.data.message || t('Request failed'))
    return result.data.data
  } catch (error) {
    if (!isAxiosError<{ message?: string }>(error) || method === 'get')
      throw error
    const message = error.response?.data?.message
    throw new Error(
      (typeof message === 'string' && message) || t('Request failed'),
      { cause: error }
    )
  }
}

export function showAgentActionError(error: Error) {
  toast.error(error.message, { id: error.message })
}
