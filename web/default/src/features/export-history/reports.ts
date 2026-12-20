import { formatLogQuota } from '@/lib/format'
import {
  costSource,
  getCostStatistics,
  repeatCostReport,
} from '../cost-statistics/api'
import { getCostExportTable } from '../cost-statistics/lib/export-data'
import { getCostExportInfoRows } from '../cost-statistics/lib/export-info'
import type {
  CostStatisticsData,
  CostStatisticsFilters,
  CostStatisticsSubject,
} from '../cost-statistics/types'
import { getProfitStatistics } from '../profit-statistics/api'
import { getProfitExportRows } from '../profit-statistics/export-data'
import type { profitMoney } from '../profit-statistics/money'
import type {
  ProfitStatisticsData,
  ProfitStatisticsFilters,
} from '../profit-statistics/types'
import { exportAllLogs } from '../usage-logs/api'
import { usageLogSheet } from '../usage-logs/lib/export-xlsx'
import type { GetLogsParams } from '../usage-logs/types'
import { generateWorkbook } from './generate'
import type { ExportRecord, ExportFile } from './storage'

type CostOptions = {
  stats: CostStatisticsData
  filters: CostStatisticsFilters
  subject: CostStatisticsSubject
  isAdmin: boolean
  isAgent: boolean
  showReconciliation: boolean
  subjectLabel?: string
}

export async function costExport(
  options: CostOptions,
  record?: ExportRecord
): Promise<ExportFile | null> {
  const { stats, filters, subject, isAdmin } = options
  let data = stats
  // Even one-page organization exports need the server's current scope check and audit entry.
  if (
    record ||
    stats.total > stats.items.length ||
    (options.isAgent && subject !== 'self')
  ) {
    const result = record
      ? await repeatCostReport(record)
      : await getCostStatistics({
          isAdmin,
          page: 1,
          pageSize: 0,
          filters,
          subject,
          exportAll: true,
        })
    if (!result.success || !result.data) throw new Error('Report unavailable')
    data = result.data
  }
  if (!data.items?.length) return null
  const source = record?.source ?? costSource(isAdmin, subject)
  const contract = record
    ? record.kind === 'platform_reconciliation'
    : options.showReconciliation
  const reconcile =
    contract ||
    source === 'reconciliation' ||
    (isAdmin && data.items.some((row) => row.agent_id != null || row.agent_own))
  let kind: ExportFile['kind'] = 'cost_aggregate'
  if (reconcile) kind = 'platform_reconciliation'
  else if (record) kind = record.kind
  else if (subject.startsWith('customer:')) kind = 'customer_bill'
  else if (subject === 'managed') kind = 'customer_bills'
  const type = record ? (record.type ?? 'all') : filters.type
  const rows = getCostExportTable(data.items, reconcile, isAdmin)
  const replayLabel =
    kind === 'customer_bill' ? data.items[0].username : '按原筛选条件'
  const info = getCostExportInfoRows(
    data,
    record ? { period: 'custom', type } : filters,
    rows[0].includes('视频计费阶段'),
    reconcile,
    record ? replayLabel : options.subjectLabel
  )
  return {
    source,
    kind,
    receipt: data.receipt,
    start: data.start_timestamp,
    end: data.end_timestamp,
    granularity: data.granularity,
    type,
    rowCount: data.items.length,
    content: await generateWorkbook({ kind: 'cost', rows, info }),
  }
}

export async function profitExport(
  stats: ProfitStatisticsData,
  filters: ProfitStatisticsFilters,
  money: ReturnType<typeof profitMoney>,
  record?: ExportRecord
): Promise<ExportFile | null> {
  let data = stats
  if (record || stats.total > stats.items.length) {
    const result = await getProfitStatistics({
      page: 1,
      pageSize: 0,
      filters,
      exportAll: true,
      replay: record,
    })
    if (!result.success || !result.data) throw new Error('Report unavailable')
    data = result.data
  }
  if (!data.items?.length) return null
  return {
    source: 'profit',
    kind: 'profit_statistics',
    start: data.start_timestamp,
    end: data.end_timestamp,
    receipt: data.receipt,
    rowCount: data.items.length,
    content: await generateWorkbook({
      kind: 'profit',
      rows: getProfitExportRows(data.items, money),
    }),
  }
}

export async function logsExport(
  filters: GetLogsParams,
  record?: ExportRecord
): Promise<ExportFile | null> {
  const result = await exportAllLogs(filters, record)
  if (!result.success) throw new Error('Report unavailable')
  if (!result.data?.length) return null
  const rows = usageLogSheet(result.data, formatLogQuota)
  return {
    source: 'logs',
    kind: 'usage_logs',
    start: result.history.start ?? filters.start_timestamp,
    end: result.history.end ?? filters.end_timestamp,
    receipt: result.history.receipt,
    rowCount: result.data.length,
    content: await generateWorkbook({ kind: 'logs', rows }),
  }
}
