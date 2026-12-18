import { z } from 'zod'

const keepFor = 30 * 86400_000
const limit = 50
const storeName = 'accounts'
const modules = ['cost', 'customers', 'billing', 'profit', 'logs'] as const
export type HistoryModule = (typeof modules)[number]
export const reportPaths = {
  self: '/api/cost_statistics/self',
  managed: '/api/cost_statistics/managed',
  admin: '/api/cost_statistics/',
  reconciliation: '/api/agents/reconciliation',
  profit: '/api/profit_statistics/',
  logs: '/api/log/export',
} as const
export type Source = keyof typeof reportPaths
export const receiptSchema = z
  .string()
  .min(40)
  .max(4096)
  .regex(/^[A-Za-z0-9_-]+$/)
const timestamp = z.number().int().positive().max(8640000000000)
// Parse on both read and write. Never persist API rows, free text, file data or URLs.
export const recordSchema = z
  .object({
    id: z
      .string()
      .max(80)
      .regex(/^[a-zA-Z0-9-]+$/),
    module: z.enum(modules),
    source: z.enum([
      'self',
      'managed',
      'admin',
      'reconciliation',
      'profit',
      'logs',
    ]),
    kind: z.enum([
      'cost_aggregate',
      'customer_bill',
      'customer_bills',
      'platform_reconciliation',
      'profit_statistics',
      'usage_logs',
    ]),
    createdAt: z.number().int().positive(),
    size: z.number().int().positive(),
    rowCount: z.number().int().positive(),
    start: timestamp.optional(),
    end: timestamp.optional(),
    granularity: z.enum(['day', 'month']).optional(),
    type: z.enum(['all', 'consume', 'refund']).optional(),
    receipt: receiptSchema.optional(),
  })
  .refine((r) => {
    if (r.start && r.end && r.start > r.end) return false
    if (r.module === 'logs' || r.source === 'logs')
      return r.module === r.source && r.kind === 'usage_logs'
    if (r.module === 'profit' || r.source === 'profit')
      return r.module === r.source && r.kind === 'profit_statistics'
    if (
      r.module === 'billing' &&
      r.source !== 'admin' &&
      r.source !== 'reconciliation'
    )
      return false
    if (r.module === 'customers' && r.source !== 'managed') return false
    return r.kind !== 'usage_logs' && r.kind !== 'profit_statistics'
  })
export type ExportRecord = z.infer<typeof recordSchema>
export type ExportFile = Omit<
  ExportRecord,
  'id' | 'createdAt' | 'size' | 'module'
> & { content: Uint8Array }
export type Change =
  | { add: ExportRecord }
  | { remove: string; module: HistoryModule }
  | { clear: HistoryModule }

export function applyChange(
  raw: unknown,
  change?: Change,
  now = Date.now()
): ExportRecord[] {
  const records: ExportRecord[] = []
  if (change && 'add' in change) records.push(recordSchema.parse(change.add))
  if (Array.isArray(raw))
    for (const value of raw) {
      const parsed = recordSchema.safeParse(value)
      if (!parsed.success) continue
      const record = parsed.data
      if (record.createdAt <= now - keepFor || record.createdAt > now + 60_000)
        continue
      if (change && 'clear' in change && change.clear === record.module)
        continue
      if (
        change &&
        'remove' in change &&
        change.module === record.module &&
        change.remove === record.id
      )
        continue
      records.push(record)
    }
  return records.sort((a, b) => b.createdAt - a.createdAt).slice(0, limit)
}

function openHistory(): Promise<IDBDatabase> {
  return new Promise((resolve, reject) => {
    const request = indexedDB.open('newapi-export-history', 1)
    let expired = false
    const fail = () => {
      expired = true
      clearTimeout(timer)
      reject(new Error('Export storage unavailable'))
    }
    const timer = setTimeout(fail, 3000)
    request.onblocked = fail
    request.onerror = fail
    request.onupgradeneeded = () => request.result.createObjectStore(storeName)
    request.onsuccess = () => {
      clearTimeout(timer)
      if (expired) {
        request.result.close()
        return
      }
      request.result.onversionchange = () => request.result.close()
      resolve(request.result)
    }
  })
}

// A single read/write transaction prevents two tabs from losing each other's updates.
const memory = new Map<string, ExportRecord[]>()
export async function updateHistory(owner: string, change?: Change) {
  let records = memory.get(owner)
  if (!records) {
    try {
      const db = await openHistory()
      try {
        await new Promise<void>((resolve, reject) => {
          const tx = db.transaction(storeName, 'readwrite')
          const store = tx.objectStore(storeName)
          const read = store.get(owner)
          tx.onabort = () => reject(tx.error)
          tx.oncomplete = () => resolve()
          read.onsuccess = () => {
            const previous: unknown = read.result
            records = applyChange(previous, change)
            if (
              change ||
              (Array.isArray(previous) && records.length !== previous.length)
            ) {
              if (records.length) store.put(records, owner)
              else store.delete(owner)
            }
          }
        })
        return { records: records ?? [], temporary: false }
      } finally {
        db.close()
      }
    } catch {
      // A failed write may still have read valid older records.
      if (!records) records = applyChange([], change)
    }
  } else records = applyChange(records, change)
  memory.set(owner, records)
  return { records, temporary: true }
}
