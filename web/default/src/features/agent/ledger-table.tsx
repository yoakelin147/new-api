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
import { useMemo, useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import {
  type ColumnDef,
  type ColumnFiltersState,
  type PaginationState,
} from '@tanstack/react-table'
import { Download01Icon } from '@hugeicons/core-free-icons'
import { HugeiconsIcon } from '@hugeicons/react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { formatQuota, formatTimestamp, quotaUnitsToDollars } from '@/lib/format'
import { createXlsxWorkbook, downloadXlsx } from '@/lib/xlsx'
import { Button } from '@/components/ui/button'
import { DataTablePage, useDataTable } from '@/components/data-table'
import { getAgentLedger, type AgentLedger } from './api'
import {
  agentQuotaModeForOperation,
  agentQuotaModeLabel,
} from './quota-adjustment'

const LEDGER_EXPORT_LIMIT = 10_000

function exportFilename() {
  const date = new Date()
  const pad = (value: number) => String(value).padStart(2, '0')
  return `agent_quota_ledger_${date.getFullYear()}${pad(date.getMonth() + 1)}${pad(date.getDate())}_${pad(date.getHours())}${pad(date.getMinutes())}${pad(date.getSeconds())}.xlsx`
}

export function AgentLedgerTable() {
  const { t } = useTranslation()
  const [pagination, setPagination] = useState<PaginationState>({
    pageIndex: 0,
    pageSize: 20,
  })
  const [keyword, setKeyword] = useState('')
  const [columnFilters, setColumnFilters] = useState<ColumnFiltersState>([])
  const operation =
    (
      columnFilters.find((filter) => filter.id === 'operation')?.value as
        | string[]
        | undefined
    )?.[0] ?? ''
  const [exporting, setExporting] = useState(false)
  const query = useQuery({
    queryKey: [
      'agent-ledger',
      pagination.pageIndex,
      pagination.pageSize,
      keyword,
      operation,
    ],
    queryFn: () =>
      getAgentLedger(pagination.pageIndex + 1, pagination.pageSize, {
        keyword,
        operation,
      }),
    placeholderData: (previous) => previous,
  })
  const columns = useMemo<ColumnDef<AgentLedger>[]>(
    () => [
      {
        accessorKey: 'created_at',
        header: t('Time'),
        cell: ({ row }) => formatTimestamp(row.original.created_at),
        meta: { mobileHidden: true },
      },
      {
        accessorKey: 'customer_username',
        header: t('Customer username'),
        cell: ({ row }) => row.original.customer_username || '-',
        meta: { mobileTitle: true },
      },
      {
        accessorKey: 'operation',
        header: t('Operation'),
        cell: ({ row }) => {
          const mode = agentQuotaModeForOperation(row.original.operation)
          return mode ? t(agentQuotaModeLabel(mode)) : row.original.operation
        },
      },
      {
        accessorKey: 'amount',
        header: t('Amount'),
        cell: ({ row }) => formatQuota(row.original.amount),
      },
      {
        accessorKey: 'agent_after',
        header: t('Agent balance'),
        cell: ({ row }) => formatQuota(row.original.agent_after),
      },
      {
        accessorKey: 'customer_after',
        header: t('Customer balance'),
        cell: ({ row }) => formatQuota(row.original.customer_after),
      },
    ],
    [t]
  )
  const data = query.data?.data
  const { table } = useDataTable({
    data: data?.items ?? [],
    columns,
    globalFilter: keyword,
    onGlobalFilterChange: (updater) => {
      setKeyword((previous) =>
        typeof updater === 'function' ? updater(previous) : updater
      )
      setPagination((previous) => ({ ...previous, pageIndex: 0 }))
    },
    columnFilters,
    onColumnFiltersChange: (updater) => {
      setColumnFilters((previous) =>
        typeof updater === 'function' ? updater(previous) : updater
      )
      setPagination((previous) => ({ ...previous, pageIndex: 0 }))
    },
    pagination,
    onPaginationChange: setPagination,
    manualFiltering: true,
    manualPagination: true,
    totalCount: data?.total ?? 0,
  })

  const handleExport = async () => {
    const total = data?.total ?? 0
    if (total === 0) {
      toast.warning(t('No data to export'))
      return
    }
    if (total > LEDGER_EXPORT_LIMIT) {
      toast.error(
        t(
          'Export supports up to {{count}} records. Narrow the customer filter.',
          {
            count: LEDGER_EXPORT_LIMIT,
          }
        )
      )
      return
    }
    setExporting(true)
    try {
      const exportedRows: AgentLedger[] = []
      const exportPageSize = 100
      const pageCount = Math.ceil(total / exportPageSize)
      for (let page = 1; page <= pageCount; page += 1) {
        const result = await getAgentLedger(page, exportPageSize, {
          keyword,
          operation,
        })
        if (!result.success || !result.data) {
          toast.error(result.message || t('Request failed'))
          return
        }
        exportedRows.push(...result.data.items)
      }
      const rows = exportedRows.map((row) => {
        const mode = agentQuotaModeForOperation(row.operation)
        return [
          formatTimestamp(row.created_at),
          row.customer_username,
          mode ? t(agentQuotaModeLabel(mode)) : row.operation,
          quotaUnitsToDollars(row.amount),
          quotaUnitsToDollars(row.agent_after),
          quotaUnitsToDollars(row.customer_after),
        ]
      })
      const content = createXlsxWorkbook({
        sheets: [
          {
            name: t('Quota ledger').slice(0, 31),
            freezeHeader: true,
            rows: [
              [
                t('Time'),
                t('Customer username'),
                t('Operation'),
                t('Amount'),
                t('Agent balance'),
                t('Customer balance'),
              ],
              ...rows,
            ],
          },
        ],
        getCellStyle: (rowIndex, columnIndex, value) => {
          if (rowIndex === 0) return 1
          if (typeof value !== 'number') return 2
          return columnIndex >= 3 ? 4 : 3
        },
      })
      downloadXlsx(exportFilename(), content)
      toast.success(t('Export completed'))
    } finally {
      setExporting(false)
    }
  }

  return (
    <DataTablePage
      table={table}
      columns={columns}
      isLoading={query.isLoading}
      isFetching={query.isFetching}
      emptyTitle={t('No data available')}
      emptyDescription={t('No records found. Try adjusting your filters.')}
      paginationInFooter={false}
      applyHeaderSize
      toolbarProps={{
        searchPlaceholder: t('Search ledger by customer username'),
        searchDebounceMs: 400,
        filters: [
          {
            columnId: 'operation',
            title: t('Operation'),
            singleSelect: true,
            options: [
              { label: t('Add'), value: 'allocate' },
              { label: t('Subtract'), value: 'reclaim' },
              { label: t('Override'), value: 'override' },
            ],
          },
        ],
        preActions: (
          <Button
            variant='outline'
            size='sm'
            disabled={exporting || query.isFetching}
            onClick={handleExport}
          >
            <HugeiconsIcon icon={Download01Icon} data-icon='inline-start' />
            {t('Export XLSX')}
          </Button>
        ),
      }}
    />
  )
}
