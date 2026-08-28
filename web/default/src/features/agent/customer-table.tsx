import { useMemo, useState, type Dispatch, type SetStateAction } from 'react'
import { useQuery } from '@tanstack/react-query'
import {
  type ColumnDef,
  type ColumnFiltersState,
  type OnChangeFn,
  type PaginationState,
  type Updater,
} from '@tanstack/react-table'
import {
  Cancel01Icon,
  PencilEdit01Icon,
  Wallet02Icon,
} from '@hugeicons/core-free-icons'
import { HugeiconsIcon } from '@hugeicons/react'
import { useTranslation } from 'react-i18next'
import { formatQuota, formatTimestamp } from '@/lib/format'
import { Avatar, AvatarFallback } from '@/components/ui/avatar'
import { Button } from '@/components/ui/button'
import { Progress } from '@/components/ui/progress'
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from '@/components/ui/tooltip'
import {
  DISABLED_ROW_DESKTOP,
  DISABLED_ROW_MOBILE,
  DataTablePage,
  useDataTable,
} from '@/components/data-table'
import { GroupBadge } from '@/components/group-badge'
import { StatusBadge, StatusBadgeList } from '@/components/status-badge'
import { getAgentCustomers, type AgentCustomer } from './api'
import type { AgentCustomerDrawerMode } from './customer-drawer'

interface AgentCustomerTableProps {
  onDelete: (customer: AgentCustomer) => void
  onOpenDrawer: (
    mode: Exclude<AgentCustomerDrawerMode, 'create'>,
    customer: AgentCustomer
  ) => void
}

function resolveUpdater<T>(updater: Updater<T>, previous: T): T {
  return typeof updater === 'function'
    ? (updater as (value: T) => T)(previous)
    : updater
}

function useFirstPageState<T>(
  value: T,
  setValue: Dispatch<SetStateAction<T>>,
  setPagination: Dispatch<SetStateAction<PaginationState>>
): [T, OnChangeFn<T>] {
  const onChange: OnChangeFn<T> = (updater) => {
    setValue((previous) => resolveUpdater(updater, previous))
    setPagination((previous) => ({ ...previous, pageIndex: 0 }))
  }
  return [value, onChange]
}

function CustomerActions({
  customer,
  onDelete,
  onOpenDrawer,
}: {
  customer: AgentCustomer
  onDelete: (customer: AgentCustomer) => void
  onOpenDrawer: AgentCustomerTableProps['onOpenDrawer']
}) {
  const { t } = useTranslation()
  const actions = [
    { label: t('Quota operation'), icon: Wallet02Icon, mode: 'quota' as const },
    {
      label: t('Edit customer'),
      icon: PencilEdit01Icon,
      mode: 'edit' as const,
    },
  ]

  return (
    <div className='flex justify-end gap-1'>
      {actions.map((action) => (
        <Tooltip key={action.mode}>
          <TooltipTrigger
            render={
              <Button
                size='icon-sm'
                variant='ghost'
                aria-label={action.label}
                onClick={() => onOpenDrawer(action.mode, customer)}
              />
            }
          >
            <HugeiconsIcon icon={action.icon} />
          </TooltipTrigger>
          <TooltipContent>{action.label}</TooltipContent>
        </Tooltip>
      ))}
      <Tooltip>
        <TooltipTrigger
          render={
            <Button
              size='icon-sm'
              variant='ghost'
              aria-label={t('Delete')}
              onClick={() => onDelete(customer)}
            />
          }
        >
          <HugeiconsIcon icon={Cancel01Icon} />
        </TooltipTrigger>
        <TooltipContent>{t('Delete')}</TooltipContent>
      </Tooltip>
    </div>
  )
}

function useCustomerColumns(
  onDelete: AgentCustomerTableProps['onDelete'],
  onOpenDrawer: AgentCustomerTableProps['onOpenDrawer']
): ColumnDef<AgentCustomer>[] {
  const { t } = useTranslation()

  return useMemo(
    () => [
      {
        accessorKey: 'username',
        header: t('Username'),
        cell: ({ row }) => {
          const customer = row.original
          const initial = (customer.display_name || customer.username)
            .charAt(0)
            .toUpperCase()
          return (
            <div className='flex min-w-[190px] items-center gap-3'>
              <Avatar>
                <AvatarFallback>{initial}</AvatarFallback>
              </Avatar>
              <div className='min-w-0'>
                <p className='truncate font-medium'>{customer.username}</p>
                {customer.display_name &&
                  customer.display_name !== customer.username && (
                    <p className='text-muted-foreground truncate text-xs'>
                      {customer.display_name}
                    </p>
                  )}
              </div>
            </div>
          )
        },
        enableHiding: false,
        size: 230,
        meta: { mobileTitle: true },
      },
      {
        id: 'role',
        header: t('Role'),
        cell: () => (
          <span className='text-muted-foreground text-sm'>{t('Customer')}</span>
        ),
        enableSorting: false,
        size: 110,
        meta: { mobileHidden: true },
      },
      {
        accessorKey: 'status',
        header: t('Status'),
        cell: ({ row }) => (
          <StatusBadge
            label={row.original.status === 1 ? t('Enabled') : t('Disabled')}
            variant={row.original.status === 1 ? 'success' : 'neutral'}
            copyable={false}
          />
        ),
        enableSorting: false,
        size: 110,
        meta: { mobileBadge: true },
      },
      {
        id: 'quota',
        accessorKey: 'quota',
        header: t('Quota'),
        cell: ({ row }) => {
          const customer = row.original
          const total = customer.quota + customer.used_quota
          const remainingPercent =
            total > 0 ? (customer.quota / total) * 100 : 0
          return (
            <Tooltip>
              <TooltipTrigger
                render={<div className='flex w-[160px] flex-col gap-1.5' />}
              >
                <div className='flex justify-between text-xs tabular-nums'>
                  <span className='font-medium'>
                    {formatQuota(customer.quota)}
                  </span>
                  <span className='text-muted-foreground'>
                    {formatQuota(total)}
                  </span>
                </div>
                <Progress value={remainingPercent} className='h-1.5' />
              </TooltipTrigger>
              <TooltipContent>
                <div className='flex flex-col gap-1 text-xs'>
                  <span>
                    {t('Remaining quota')}: {formatQuota(customer.quota)}
                  </span>
                  <span>
                    {t('Used quota')}: {formatQuota(customer.used_quota)}
                  </span>
                </div>
              </TooltipContent>
            </Tooltip>
          )
        },
        size: 190,
      },
      {
        id: 'group_ratios',
        header: t('Group pricing'),
        cell: ({ row }) => {
          const ratios = Object.entries(row.original.group_ratios ?? {})
          return (
            <StatusBadgeList
              items={ratios}
              max={2}
              getKey={([group]) => group}
              renderItem={([group, ratio]) => (
                <GroupBadge group={group} ratio={ratio} />
              )}
            />
          )
        },
        enableSorting: false,
        size: 250,
      },
      {
        accessorKey: 'created_at',
        header: t('Created At'),
        cell: ({ row }) => (
          <span className='text-muted-foreground text-sm whitespace-nowrap'>
            {formatTimestamp(row.original.created_at)}
          </span>
        ),
        size: 180,
        meta: { mobileHidden: true },
      },
      {
        id: 'actions',
        header: t('Actions'),
        cell: ({ row }) => (
          <CustomerActions
            customer={row.original}
            onDelete={onDelete}
            onOpenDrawer={onOpenDrawer}
          />
        ),
        enableHiding: false,
        enableSorting: false,
        size: 160,
        meta: { pinned: 'right' as const },
      },
    ],
    [onDelete, onOpenDrawer, t]
  )
}

export function AgentCustomerTable({
  onDelete,
  onOpenDrawer,
}: AgentCustomerTableProps) {
  const { t } = useTranslation()
  const columns = useCustomerColumns(onDelete, onOpenDrawer)
  const [pagination, setPagination] = useState<PaginationState>({
    pageIndex: 0,
    pageSize: 20,
  })
  const [globalFilterState, setGlobalFilter] = useState('')
  const [columnFiltersState, setColumnFilters] = useState<ColumnFiltersState>(
    []
  )
  const [globalFilter, onGlobalFilterChange] = useFirstPageState(
    globalFilterState,
    setGlobalFilter,
    setPagination
  )
  const [columnFilters, onColumnFiltersChange] = useFirstPageState(
    columnFiltersState,
    setColumnFilters,
    setPagination
  )
  const status =
    (
      columnFilters.find((filter) => filter.id === 'status')?.value as
        | string[]
        | undefined
    )?.[0] ?? ''
  const query = useQuery({
    queryKey: [
      'agent-customers',
      pagination.pageIndex + 1,
      pagination.pageSize,
      globalFilter,
      status,
    ],
    queryFn: () =>
      getAgentCustomers(pagination.pageIndex + 1, pagination.pageSize, {
        keyword: globalFilter,
        status,
      }),
    placeholderData: (previousData) => previousData,
  })
  const data = query.data?.data
  const { table } = useDataTable({
    data: data?.items ?? [],
    columns,
    globalFilter,
    columnFilters,
    pagination,
    onGlobalFilterChange,
    onColumnFiltersChange,
    onPaginationChange: setPagination,
    manualFiltering: true,
    manualPagination: true,
    totalCount: data?.total ?? 0,
  })

  return (
    <DataTablePage
      table={table}
      columns={columns}
      isLoading={query.isLoading}
      isFetching={query.isFetching}
      emptyTitle={query.isError ? t('Loading failed') : t('No customers yet')}
      emptyDescription={t('No records found. Try adjusting your filters.')}
      skeletonKeyPrefix='agent-customers-skeleton'
      applyHeaderSize
      toolbarProps={{
        searchPlaceholder: t('Search customers by username, name or email'),
        searchDebounceMs: 400,
        filters: [
          {
            columnId: 'status',
            title: t('Status'),
            singleSelect: true,
            options: [
              { label: t('Enabled'), value: '1' },
              { label: t('Disabled'), value: '2' },
            ],
          },
        ],
      }}
      getRowClassName={(row, { isMobile }) =>
        row.original.status === 2
          ? isMobile
            ? DISABLED_ROW_MOBILE
            : DISABLED_ROW_DESKTOP
          : undefined
      }
    />
  )
}
