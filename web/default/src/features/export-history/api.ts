import { api } from '@/lib/api'
import {
  receiptSchema,
  reportPaths,
  type ExportRecord,
  type Source,
} from './storage'

export type ReportMetadata = { receipt?: string; start?: number; end?: number }

// Requests for a past report are always bound to a fixed application route.
// Even on an old server, a missing/invalid receipt must never run an unfiltered query.
export async function fetchReport<
  T extends { success: boolean; message?: string; data?: unknown },
>(
  source: Source,
  query: URLSearchParams | ExportRecord
): Promise<T & { history: ReportMetadata }> {
  const route = reportPaths[source]
  const replay = !(query instanceof URLSearchParams)
  const headers: Record<string, string> = {}
  let url: string
  if (replay) {
    if (query.source !== source) throw new Error('Invalid report scope')
    headers['X-Export-Receipt'] = receiptSchema.parse(query.receipt)
    url = route.replace(/\/$/, '') + '/replay'
  } else {
    query.set('history', '1')
    url = `${route}?${query}`
  }
  const res = await api.get<T>(url, {
    headers,
    disableDuplicate: true,
    skipBusinessError: true,
    skipErrorHandler: replay,
  })
  const receipt = receiptSchema.safeParse(res.headers['x-export-receipt']).data
  const range = String(res.headers['x-export-range'] ?? '')
    .split(',')
    .map(Number)
  const history: ReportMetadata = {
    receipt,
    start: range[0] || undefined,
    end: range[1] || undefined,
  }
  if (
    replay &&
    (!res.data.success ||
      !receipt ||
      history.start !== query.start ||
      history.end !== query.end)
  )
    throw new Error('Invalid export response')
  return { ...res.data, history }
}
