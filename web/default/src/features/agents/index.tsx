import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import {
  Building2,
  RotateCcw,
  Pencil,
  Plus,
  ReceiptText,
  Search,
  Tags,
  Wallet,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { useAuthStore } from '@/stores/auth-store'
import { getCurrencyLabel } from '@/lib/currency'
import {
  formatLogQuota,
  formatTimestampToDate,
  parseQuotaFromDollars,
} from '@/lib/format'
import { isAdminRole } from '@/lib/roles'
import { cn } from '@/lib/utils'
import { useDebounce } from '@/hooks/use-debounce'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Checkbox } from '@/components/ui/checkbox'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Progress } from '@/components/ui/progress'
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetFooter,
  SheetHeader,
  SheetTitle,
} from '@/components/ui/sheet'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import {
  sideDrawerContentClassName,
  sideDrawerHeaderClassName,
  sideDrawerFormClassName,
  sideDrawerFooterClassName,
} from '@/components/drawer-layout'
import { RatioInput } from '@/components/ratio-input'
import { OverviewPagination } from '@/features/model-overview/pagination'
import { ManagedAccountDrawer } from '@/features/users/components/managed-account-drawer'
import { AgentPage } from './agent-page'
import { request, showAgentActionError } from './api'
import { CustomerBatchGroupDialog } from './customer-batch-group-dialog'
import {
  CustomerActionDialog,
  CustomerActions,
  CustomerBalance,
  CustomerColumnMenu,
  CustomerSortButton,
  type CustomerAction,
  type CustomerSort,
} from './customer-table'
import { GroupPager, PaginatedGroups } from './group-pagination'
import { GroupPicker } from './group-picker'
import { collectGroupRates, countConfiguredRates } from './group-rates'
import { OrganizationGroups, type AgentProfile } from './organization-groups'

type GroupPolicy = { cost: number }
type Account = {
  id: string | number
  username: string
  display_name: string
  group: string
  user_group?: string
  agent_remark?: string
  quota: number
  status: number
  can_enable?: boolean
  last_login_at?: number
  used_quota?: number
  agent_held_quota?: number
  group_ratios?: Record<string, number>
}
type Page<T> = { total: number; items: T[] | null }
type CustomerSelection = { ids: Set<Account['id']> } | { matching: number }
const MAX_SELECTED_CUSTOMERS = 500
type Pricing = {
  groups: Record<string, GroupPolicy>
  platform_groups: Record<string, number>
}
type Editor =
  | { kind: 'create' }
  | { kind: 'pricing' | 'customer'; account: Account }
  | { kind: 'balance'; account: Account; direction?: 'add' | 'subtract' }

export type OrganizationSection = 'customers' | 'pricing'

export function AgentCenter({
  section = 'customers',
}: { section?: OrganizationSection } = {}) {
  const { t } = useTranslation()
  const user = useAuthStore((state) => state.auth.user)
  const admin = isAdminRole(user?.role)
  const pricingView = section === 'pricing'
  const customerView = !admin && !pricingView
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(20)
  const [sort, setSort] = useState<CustomerSort>()
  const [columns, setColumns] = useState({
    status: true,
    group: true,
    pricing: true,
    lastLogin: true,
  })
  const [confirmation, setConfirmation] = useState<{
    row: Account
    action: CustomerAction
  } | null>(null)
  const sortBy = (next: CustomerSort) => {
    setSort(next)
    setPage(1)
  }
  const [search, setSearch] = useState('')
  const [status, setStatus] = useState('')
  const [group, setGroup] = useState('')
  const [selection, setSelection] = useState<CustomerSelection | null>(null)
  const [batchOpen, setBatchOpen] = useState(false)
  const keyword = useDebounce(search.trim(), 350)
  const [editor, setEditor] = useState<Editor | null>(null)
  const [editingAccount, setEditingAccount] = useState<Account | null>(null)
  const cache = useQueryClient()
  const accountPath = admin ? '/api/admin/agents/' : '/api/agents/customers'
  const queryPage = search.trim() === keyword ? page : 1
  const params = new URLSearchParams({
    p: String(queryPage),
    page_size: String(pageSize),
    ...(sort && { sort: sort.field, order: sort.order }),
    q: keyword,
    status,
    user_group: group,
  })
  const accounts = useQuery({
    queryKey: ['reseller', user?.id, accountPath, params.toString()],
    queryFn: ({ signal }) =>
      request<Page<Account>>(
        'get',
        `${accountPath}?${params}`,
        undefined,
        signal
      ),
    enabled: search.trim() === keyword,
  })
  const profile = useQuery({
    queryKey: ['reseller', user?.id, 'profile'],
    queryFn: ({ signal }) =>
      request<AgentProfile>('get', '/api/agents/profile', undefined, signal),
    enabled: !admin,
  })
  const groupOptions = [
    {
      key: '',
      name: `${t('Default')} · ${profile.data?.default_group ?? '—'}`,
    },
    ...Object.entries(profile.data?.user_groups ?? {})
      .sort(([a], [b]) => a.localeCompare(b))
      .map(([key, group]) => ({ key, name: group.name })),
  ]
  const groupFilters = [
    { key: '', name: t(pricingView ? 'All' : 'All groups') },
    ...groupOptions.map((option) =>
      option.key === ''
        ? {
            key: 'default',
            name: pricingView ? t('Default group') : option.name,
          }
        : option
    ),
  ]
  const selectGroupFilter = (value: string) => {
    if (value !== group) setSelection(null)
    setGroup(value)
    setPage(1)
  }
  const reloadOrganization = () => {
    void cache.invalidateQueries({ queryKey: ['reseller', user?.id] })
  }
  const title = admin
    ? 'Resellers'
    : (
        {
          customers: 'Customer management',
          pricing: 'Pricing management',
        } as const
      )[section]
  const description = admin
    ? 'Configure contract rates and allocation balances for resellers.'
    : (
        {
          customers: 'Allocate quota and manage access for your customers.',
          pricing:
            'Customer rates cannot be lower than the contract rate for each authorized group.',
        } as const
      )[section]
  const pageCount = Math.max(
    1,
    Math.ceil((accounts.data?.total ?? 0) / pageSize)
  )
  const defaultGroup = profile.data?.default_group
  const contractGroups = Object.entries(profile.data?.groups ?? {}).sort(
    ([a], [b]) =>
      a === defaultGroup ? -1 : b === defaultGroup ? 1 : a.localeCompare(b)
  )
  const switchCustomerGroup = useMutation({
    mutationFn: ({ id, next }: { id: Account['id']; next: string }) =>
      request('patch', `/api/agents/customers/${id}`, { user_group: next }),
    onError: showAgentActionError,
    onSuccess: () => {
      // A customer moved out of a filtered list can leave its final page empty.
      if (group && accounts.data?.items?.length === 1 && page > 1)
        setPage(page - 1)
      reloadOrganization()
      toast.success(t('Saved successfully'))
    },
  })
  const canSelect = !admin
  const matching =
    selection && 'matching' in selection ? selection.matching : undefined
  const selectedIDs =
    selection && 'ids' in selection ? selection.ids : undefined
  const batchGroup = useMutation({
    mutationFn: (target: string) => {
      const scope =
        matching != null
          ? {
              filter: { q: keyword, status: Number(status), user_group: group },
              expected_count: matching,
            }
          : { customer_refs: [...(selectedIDs ?? [])] }
      return request<{ changed: number }>(
        'post',
        '/api/agents/customers/batch-group',
        {
          ...scope,
          user_group: target,
        }
      )
    },
    onError: showAgentActionError,
    onSuccess: ({ changed }) => {
      setBatchOpen(false)
      setSelection(null)
      setPage(1)
      reloadOrganization()
      toast.success(
        t('Updated groups for {{count}} customers', { count: changed })
      )
    },
  })
  const selectedCount = matching ?? selectedIDs?.size ?? 0
  const rows = accounts.data?.items ?? []
  const pageSelected =
    matching != null
      ? rows.length
      : rows.filter(({ id }) => selectedIDs?.has(id)).length
  const batchBusy =
    batchGroup.isPending ||
    switchCustomerGroup.isPending ||
    accounts.isFetching ||
    search.trim() !== keyword
  const selectCustomers = (ids: Account['id'][], checked: boolean) => {
    const next = new Set(selectedIDs)
    for (const id of ids) {
      if (checked) next.add(id)
      else next.delete(id)
    }
    if (next.size > MAX_SELECTED_CUSTOMERS) {
      toast.error(
        t(
          'Select up to {{count}} customers manually, or select all matching customers.',
          { count: MAX_SELECTED_CUSTOMERS }
        )
      )
      return
    }
    setSelection(next.size ? { ids: next } : null)
  }
  const resetFilters = () => {
    setSearch('')
    setStatus('')
    setGroup('')
    setSort(undefined)
    setSelection(null)
    setPage(1)
  }

  const customerSearch = (
    <div className='relative w-full sm:w-64'>
      <Search
        aria-hidden='true'
        className='text-muted-foreground pointer-events-none absolute start-2.5 top-2.5 size-4'
      />
      <Input
        className='ps-8'
        value={search}
        maxLength={80}
        disabled={batchGroup.isPending}
        aria-label={t('Search customers')}
        placeholder={t('Search customers')}
        onChange={(event) => {
          setSearch(event.target.value)
          setSelection(null)
          setPage(1)
        }}
      />
    </div>
  )

  return (
    <AgentPage fill={customerView}>
      <header
        className={cn(
          'flex flex-wrap items-center justify-between gap-3',
          !customerView &&
            'border-border/70 bg-muted/25 rounded-2xl border px-4 py-3 sm:px-5'
        )}
      >
        <div className='flex items-center gap-3'>
          {!customerView && (
            <span className='bg-background text-foreground ring-border flex size-10 shrink-0 items-center justify-center rounded-xl ring-1'>
              {pricingView ? (
                <Tags className='size-5' aria-hidden='true' />
              ) : (
                <Building2 className='size-5' aria-hidden='true' />
              )}
            </span>
          )}
          <div>
            <h1
              id='agent-page-title'
              className='text-xl font-semibold tracking-tight'
            >
              {t(title)}
            </h1>
            {!customerView && (
              <p className='text-muted-foreground mt-1 text-sm'>
                {t(description)}
              </p>
            )}
          </div>
          {customerView && (
            <span className='text-muted-foreground hidden text-sm md:inline'>
              {t('Available allocation balance')} ·{' '}
              <strong className='text-foreground tabular-nums'>
                {profile.data ? formatLogQuota(profile.data.quota) : '—'}
              </strong>
            </span>
          )}
        </div>
        {customerView && (
          <div className='flex flex-wrap items-center gap-2'>
            {profile.data && (
              <OrganizationGroups
                createOnly
                profile={profile.data}
                onChange={reloadOrganization}
              />
            )}
            <Button onClick={() => setEditor({ kind: 'create' })}>
              <Plus aria-hidden='true' />
              {t('Create customer')}
            </Button>
          </div>
        )}
      </header>
      {profile.error && (
        <p role='alert' className='text-destructive text-sm'>
          {profile.error.message}
        </p>
      )}
      <div
        className={cn(
          'min-w-0',
          customerView && 'flex min-h-0 flex-1 flex-col'
        )}
        aria-busy={accounts.isFetching}
      >
        <Card
          className={cn(
            'gap-3 shadow-none',
            customerView &&
              'min-h-0 flex-1 overflow-visible rounded-none py-0 ring-0'
          )}
        >
          {admin && (
            <CardHeader className='flex items-center justify-between gap-3'>
              <CardTitle>{t('Users')}</CardTitle>
              {accounts.data && (
                <Badge variant='secondary'>{accounts.data.total}</Badge>
              )}
            </CardHeader>
          )}
          {customerView && (
            <CardHeader className='flex flex-wrap items-center gap-2 px-0'>
              {customerSearch}
              <select
                className='bg-background h-9 rounded-full border border-dashed px-3 text-sm'
                value={status}
                disabled={batchGroup.isPending}
                aria-label={t('Status')}
                onChange={(event) => {
                  setStatus(event.target.value)
                  setSelection(null)
                  setPage(1)
                }}
              >
                <option value=''>{t('All statuses')}</option>
                <option value='1'>{t('Enabled')}</option>
                <option value='2'>{t('Disabled')}</option>
              </select>
              <GroupPicker
                value={group}
                label={t('User group')}
                options={groupFilters}
                disabled={batchGroup.isPending}
                onChange={selectGroupFilter}
              />
              <div className='ms-auto flex items-center gap-2'>
                <Button
                  variant='outline'
                  onClick={resetFilters}
                  disabled={batchGroup.isPending}
                >
                  <RotateCcw aria-hidden='true' />
                  {t('Reset')}
                </Button>
                <CustomerColumnMenu columns={columns} onChange={setColumns} />
              </div>
            </CardHeader>
          )}
          {pricingView && (
            <CardHeader className='min-w-0 gap-3'>
              <div className='flex flex-wrap items-center justify-between gap-2'>
                {customerSearch}
                {profile.data && (
                  <OrganizationGroups
                    profile={profile.data}
                    onChange={(removedKey) => {
                      if (removedKey === group) selectGroupFilter('')
                      reloadOrganization()
                    }}
                  />
                )}
              </div>
              <div
                role='group'
                aria-label={t('User group')}
                className='flex max-h-24 min-w-0 flex-wrap gap-1.5 overflow-y-auto px-0.5 py-1'
              >
                {groupFilters.map(({ key, name }) => (
                  <Button
                    key={key}
                    type='button'
                    size='sm'
                    variant={key === group ? 'default' : 'outline'}
                    className='h-7 max-w-full rounded-full px-2.5'
                    aria-pressed={key === group}
                    disabled={batchGroup.isPending}
                    title={name}
                    onClick={() => selectGroupFilter(key)}
                  >
                    {key && (
                      <span
                        aria-hidden='true'
                        className='size-1.5 shrink-0 rounded-full bg-current opacity-60'
                      />
                    )}
                    <span className='truncate'>{name}</span>
                  </Button>
                ))}
              </div>
            </CardHeader>
          )}
          <CardContent
            className={
              customerView ? 'flex min-h-0 flex-1 flex-col px-0' : undefined
            }
          >
            {accounts.isLoading && (
              <p className='py-3 text-sm' role='status'>
                {t('Loading...')}
              </p>
            )}
            {accounts.error && (
              <p role='alert' className='text-destructive py-3 text-sm'>
                {accounts.error.message}
              </p>
            )}
            {canSelect && selectedCount > 0 && (
              <div className='bg-muted/40 mb-3 flex flex-wrap items-center gap-x-2 gap-y-1.5 rounded-lg px-2.5 py-2'>
                <span aria-live='polite' className='text-sm font-medium'>
                  {t('Selected {{count}}', { count: selectedCount })}
                </span>
                {matching == null &&
                  (accounts.data?.total ?? 0) > selectedCount &&
                  (accounts.data?.total ?? 0) > rows.length && (
                    <Button
                      type='button'
                      variant='ghost'
                      size='sm'
                      disabled={batchBusy}
                      onClick={() => {
                        if (accounts.data)
                          setSelection({ matching: accounts.data.total })
                      }}
                    >
                      {t('Select all {{count}} matching customers', {
                        count: accounts.data?.total,
                      })}
                    </Button>
                  )}
                <Button
                  type='button'
                  size='sm'
                  variant='outline'
                  disabled={!profile.data || batchBusy}
                  onClick={() => setBatchOpen(true)}
                >
                  {t('Batch change user group')}
                </Button>
                <Button
                  type='button'
                  size='sm'
                  variant='ghost'
                  disabled={batchGroup.isPending}
                  onClick={() => setSelection(null)}
                >
                  {t('Clear selection')}
                </Button>
              </div>
            )}
            <div
              className={
                customerView
                  ? 'min-h-52 flex-1 [scrollbar-gutter:stable] overflow-auto rounded-xl border [&>[data-slot=table-container]]:overflow-visible'
                  : undefined
              }
            >
              <Table
                aria-busy={accounts.isFetching || batchGroup.isPending}
                className={customerView ? '[&_td]:py-3' : undefined}
              >
                <TableHeader
                  className={
                    customerView ? 'bg-muted sticky top-0 z-20' : 'bg-muted/40'
                  }
                >
                  <TableRow>
                    {canSelect && (
                      <TableHead className='w-10 ps-3'>
                        <Checkbox
                          aria-label={
                            matching == null
                              ? t('Select current page')
                              : t('Clear selection')
                          }
                          checked={
                            rows.length > 0 && pageSelected === rows.length
                          }
                          indeterminate={
                            pageSelected > 0 && pageSelected < rows.length
                          }
                          disabled={rows.length === 0 || batchBusy}
                          onCheckedChange={(checked) => {
                            if (matching != null) setSelection(null)
                            else
                              selectCustomers(
                                rows.map(({ id }) => id),
                                checked
                              )
                          }}
                        />
                      </TableHead>
                    )}
                    <TableHead
                      className={
                        customerView
                          ? 'min-w-[calc(100cqw-9rem)] sm:min-w-44'
                          : undefined
                      }
                    >
                      {customerView ? (
                        <CustomerSortButton
                          label={t('Username')}
                          field='username'
                          sort={sort}
                          onSort={sortBy}
                        />
                      ) : (
                        t(pricingView ? 'Customer' : 'Username')
                      )}
                    </TableHead>
                    {!pricingView && columns.status && (
                      <TableHead>{t('Status')}</TableHead>
                    )}
                    {columns.group && (
                      <TableHead>{t(admin ? 'Group' : 'User group')}</TableHead>
                    )}
                    {!pricingView && (
                      <TableHead>
                        {customerView ? (
                          <CustomerSortButton
                            label={
                              t('Balance') + ' (' + getCurrencyLabel() + ')'
                            }
                            field='quota'
                            sort={sort}
                            onSort={sortBy}
                          />
                        ) : (
                          t('Balance')
                        )}
                      </TableHead>
                    )}
                    {!admin && columns.pricing && (
                      <TableHead>{t('Pricing configuration')}</TableHead>
                    )}
                    {customerView && columns.lastLogin && (
                      <TableHead>
                        <CustomerSortButton
                          label={t('Last Login')}
                          field='last_login_at'
                          sort={sort}
                          onSort={sortBy}
                        />
                      </TableHead>
                    )}
                    <TableHead
                      className={cn(
                        'text-end',
                        customerView &&
                          'bg-muted sticky end-0 z-10 w-14 pe-3 sm:w-40 sm:pe-4'
                      )}
                    >
                      {t('Actions')}
                    </TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {rows.map((row) => {
                    const routeGroup = profile.data?.default_group ?? row.group
                    const organizationGroup = row.user_group
                      ? profile.data?.user_groups?.[row.user_group]
                      : undefined
                    const configured = profile.data
                      ? countConfiguredRates(
                          profile.data.groups,
                          row.group_ratios
                        )
                      : 0
                    return (
                      <TableRow
                        key={row.id}
                        data-state={
                          canSelect &&
                          (matching != null || selectedIDs?.has(row.id))
                            ? 'selected'
                            : undefined
                        }
                      >
                        {canSelect && (
                          <TableCell className='ps-3'>
                            <Checkbox
                              aria-label={`${t('Select row')}: ${row.display_name || row.username}`}
                              checked={
                                matching != null || !!selectedIDs?.has(row.id)
                              }
                              disabled={matching != null || batchBusy}
                              onCheckedChange={(checked) =>
                                selectCustomers([row.id], checked)
                              }
                            />
                          </TableCell>
                        )}
                        <TableCell className='py-3'>
                          <div className='flex items-center gap-2.5'>
                            <span
                              aria-hidden='true'
                              className={cn(
                                'flex size-8 shrink-0 items-center justify-center text-xs font-semibold',
                                customerView
                                  ? 'rounded-full text-white'
                                  : 'bg-muted text-foreground rounded-lg',
                                customerView &&
                                  [
                                    'bg-emerald-600',
                                    'bg-sky-600',
                                    'bg-violet-600',
                                    'bg-rose-600',
                                    'bg-teal-600',
                                  ][row.username.charCodeAt(0) % 5]
                              )}
                            >
                              {Array.from(
                                customerView
                                  ? row.username
                                  : row.display_name || row.username
                              )[0]?.toUpperCase()}
                            </span>
                            <div>
                              <p
                                className='max-w-52 truncate font-medium'
                                title={
                                  customerView
                                    ? row.username
                                    : row.display_name || row.username
                                }
                              >
                                {customerView
                                  ? row.username
                                  : row.display_name || row.username}
                              </p>
                              {customerView && (
                                <p className='text-muted-foreground sm:hidden'>
                                  {formatLogQuota(row.quota)}
                                </p>
                              )}
                              {(admin ||
                                (row.display_name &&
                                  row.display_name !== row.username)) && (
                                <p
                                  className={cn(
                                    'text-muted-foreground max-w-52 truncate text-xs',
                                    customerView && 'hidden sm:block'
                                  )}
                                >
                                  {[
                                    row.display_name &&
                                      row.display_name !== row.username &&
                                      (customerView
                                        ? row.display_name
                                        : row.username),
                                    admin && `#${row.id}`,
                                  ]
                                    .filter(Boolean)
                                    .join(' · ')}
                                </p>
                              )}
                            </div>
                          </div>
                        </TableCell>
                        {!pricingView && columns.status && (
                          <TableCell>
                            <Badge
                              className={
                                customerView
                                  ? cn(
                                      'border-0 bg-transparent p-0',
                                      row.status === 1
                                        ? 'text-emerald-700 dark:text-emerald-400'
                                        : 'text-destructive'
                                    )
                                  : undefined
                              }
                              variant={
                                row.status === 1 ? 'secondary' : 'outline'
                              }
                            >
                              {t(row.status === 1 ? 'Enabled' : 'Disabled')}
                            </Badge>
                          </TableCell>
                        )}
                        {columns.group && (
                          <TableCell>
                            <div className='flex items-center gap-1.5'>
                              <Badge
                                variant={
                                  organizationGroup ? 'secondary' : 'outline'
                                }
                                title={organizationGroup?.name}
                                className={cn(
                                  'max-w-40',
                                  customerView &&
                                    organizationGroup &&
                                    'bg-sky-500/10 text-sky-700 dark:text-sky-400'
                                )}
                              >
                                <span className='truncate'>
                                  {admin
                                    ? row.group
                                    : (organizationGroup?.name ??
                                      `${t('Default')} · ${routeGroup}`)}
                                </span>
                              </Badge>
                              {!admin &&
                                profile.data &&
                                (groupOptions.length > 1 || row.user_group) && (
                                  <GroupPicker
                                    iconOnly
                                    value={row.user_group ?? ''}
                                    label={t('Switch user group for {{name}}', {
                                      name: row.display_name || row.username,
                                    })}
                                    options={groupOptions}
                                    disabled={
                                      switchCustomerGroup.isPending ||
                                      batchGroup.isPending ||
                                      accounts.isFetching
                                    }
                                    onChange={(next) =>
                                      switchCustomerGroup.mutateAsync({
                                        id: row.id,
                                        next,
                                      })
                                    }
                                  />
                                )}
                            </div>
                          </TableCell>
                        )}
                        {!pricingView && (
                          <TableCell>
                            {customerView ? (
                              <CustomerBalance row={row} />
                            ) : (
                              formatLogQuota(row.quota)
                            )}
                          </TableCell>
                        )}
                        {!admin && columns.pricing && (
                          <TableCell>
                            {profile.data ? (
                              <div
                                className='flex w-fit items-center gap-2'
                                title={t('Personal rates / authorized groups')}
                              >
                                {contractGroups.length > 0 && (
                                  <Progress
                                    value={configured}
                                    max={contractGroups.length}
                                    aria-valuetext={`${configured}/${contractGroups.length}`}
                                    aria-label={t(
                                      'Personal rates / authorized groups'
                                    )}
                                    className='w-16 [&_[data-slot=progress-indicator]]:bg-emerald-600'
                                  />
                                )}
                                <span className='font-mono text-xs tabular-nums'>
                                  {configured}/{contractGroups.length}
                                </span>
                              </div>
                            ) : (
                              '—'
                            )}
                          </TableCell>
                        )}
                        {customerView && columns.lastLogin && (
                          <TableCell className='text-muted-foreground'>
                            {formatTimestampToDate(row.last_login_at)}
                          </TableCell>
                        )}
                        <TableCell
                          className={
                            customerView
                              ? 'bg-card group-hover:bg-muted group-data-[state=selected]:bg-muted sticky end-0 z-10 border-s'
                              : undefined
                          }
                        >
                          {customerView ? (
                            <CustomerActions
                              row={row}
                              busy={batchBusy}
                              onEdit={() => setEditingAccount(row)}
                              onBalance={(direction) =>
                                setEditor({
                                  kind: 'balance',
                                  account: row,
                                  direction,
                                })
                              }
                              onPricing={() =>
                                setEditor({ kind: 'customer', account: row })
                              }
                              onAction={(action) =>
                                setConfirmation({ row, action })
                              }
                            />
                          ) : (
                            <div className='flex justify-end gap-2'>
                              <Button
                                size='sm'
                                variant='outline'
                                onClick={() =>
                                  setEditor({
                                    kind: admin ? 'pricing' : 'customer',
                                    account: row,
                                  })
                                }
                              >
                                <Pencil aria-hidden='true' />
                                {t(admin ? 'Group pricing' : 'Edit pricing')}
                              </Button>
                              {!pricingView && (
                                <Button
                                  size='sm'
                                  variant='outline'
                                  onClick={() =>
                                    setEditor({ kind: 'balance', account: row })
                                  }
                                >
                                  <Wallet aria-hidden='true' />
                                  {t(
                                    admin
                                      ? 'Adjust balance'
                                      : 'Allocate / reclaim'
                                  )}
                                </Button>
                              )}
                              {admin && (
                                <Link
                                  className='text-primary inline-flex items-center px-2 text-sm'
                                  to='/agents/$section'
                                  params={{ section: 'billing' }}
                                  search={{ agentId: Number(row.id) }}
                                >
                                  <ReceiptText
                                    className='me-1.5 size-4'
                                    aria-hidden='true'
                                  />
                                  {t('Platform reconciliation')}
                                </Link>
                              )}
                            </div>
                          )}
                        </TableCell>
                      </TableRow>
                    )
                  })}
                </TableBody>
              </Table>
              {accounts.data && !accounts.data.items?.length && (
                <p className='text-muted-foreground py-5 text-center text-sm'>
                  {t('No results found.')}
                </p>
              )}
            </div>
            {customerView && (
              <OverviewPagination
                result={{
                  page,
                  page_size: pageSize,
                  total: accounts.data?.total ?? 0,
                  items: rows,
                }}
                updating={batchBusy}
                onPage={setPage}
                onPageSize={(next) => {
                  setPageSize(next)
                  setPage(1)
                }}
              />
            )}
            {!customerView && pageCount > 1 && (
              <div className='mt-4'>
                <GroupPager
                  page={page}
                  total={pageCount}
                  onChange={setPage}
                  busy={batchBusy}
                />
              </div>
            )}
          </CardContent>
        </Card>
      </div>
      {batchOpen && (
        <CustomerBatchGroupDialog
          count={selectedCount}
          groups={groupOptions}
          pending={batchGroup.isPending}
          canConfirm={!batchBusy && selectedCount > 0}
          onClose={() => setBatchOpen(false)}
          onConfirm={(target) => batchGroup.mutate(target)}
        />
      )}
      {confirmation && (
        <CustomerActionDialog
          {...confirmation}
          onClose={() => setConfirmation(null)}
          onRefresh={reloadOrganization}
          onSuccess={() => {
            if (confirmation.action !== 'inherit') {
              setSelection(null)
              if (status && rows.length === 1 && page > 1) setPage(page - 1)
            }
            setConfirmation(null)
            reloadOrganization()
            toast.success(t('Saved successfully'))
          }}
        />
      )}
      {editingAccount && (
        <ManagedAccountDrawer
          key={editingAccount.id}
          mode='agent'
          account={editingAccount}
          onSaved={reloadOrganization}
          onClose={() => setEditingAccount(null)}
        />
      )}
      {editor && (
        <AgentEditor
          editor={editor}
          viewerId={user?.id}
          admin={admin}
          profile={profile.data}
          customerGroups={contractGroups}
          groupOptions={groupOptions}
          available={profile.data?.quota}
          done={reloadOrganization}
          close={() => setEditor(null)}
        />
      )}
    </AgentPage>
  )
}

function AgentEditor(props: {
  editor: Editor
  admin: boolean
  viewerId?: number
  profile?: AgentProfile
  customerGroups: [string, GroupPolicy][]
  groupOptions: { key: string; name: string }[]
  available?: number
  done: () => void
  close: () => void
}) {
  const { t } = useTranslation()
  const { editor, customerGroups } = props
  const [open, setOpen] = useState(true)
  const account = 'account' in editor ? editor.account : undefined
  const [key] = useState(() => crypto.randomUUID())
  const pricing = useQuery({
    queryKey: ['reseller', props.viewerId, 'pricing', account?.id],
    queryFn: () =>
      request<Pricing>('get', `/api/admin/agents/${account?.id}/pricing`),
    enabled: editor.kind === 'pricing',
  })
  const [enabled, setEnabled] = useState<Record<string, boolean>>({})
  const [rates, setRates] = useState<Record<string, string>>({})
  const writeRate = (name: string, value: string) =>
    setRates((current) => ({ ...current, [name]: value }))
  const isGroupEnabled = (name: string) =>
    Object.hasOwn(enabled, name)
      ? enabled[name]
      : Object.hasOwn(pricing.data?.groups ?? {}, name)
  const [selectedGroup, setSelectedGroup] = useState(account?.user_group ?? '')
  const inheritedRates = props.profile?.user_groups?.[selectedGroup]?.ratios
  const adminGroups = Object.entries(pricing.data?.platform_groups ?? {})
    .filter(([name]) => name !== 'auto')
    .sort(([a], [b]) => a.localeCompare(b))
  const invalidRate = (name: string) => `${name} · ${t('Invalid rate')}`
  const customerInput = (name: string, policy: GroupPolicy) => {
    const existing = account?.group_ratios?.[name]
    return {
      value:
        (Object.hasOwn(rates, name) ? rates[name] : undefined) ??
        (typeof existing === 'number'
          ? String(Math.max(policy.cost, existing))
          : ''),
      min: policy.cost,
    }
  }
  const adminValue = (name: string, platform: number) =>
    (Object.hasOwn(rates, name) ? rates[name] : undefined) ??
    String(pricing.data?.groups?.[name]?.cost ?? platform)
  const mutation = useMutation({
    mutationFn: async (form: FormData) => {
      const user_group = selectedGroup
      switch (editor.kind) {
        case 'create':
          return request('post', '/api/agents/customers', {
            username: form.get('username'),
            password: form.get('password'),
            user_group,
          })
        case 'customer': {
          const patch = {
            ...(user_group !== (account?.user_group ?? '') && { user_group }),
            ...(Object.keys(rates).length > 0 && {
              group_ratios: collectGroupRates(
                customerGroups,
                customerInput,
                invalidRate
              ),
              replace_group_ratios: true,
            }),
          }
          if (Object.keys(patch).length === 0) return
          return request('patch', `/api/agents/customers/${account?.id}`, patch)
        }
        case 'balance': {
          const amount = parseQuotaFromDollars(Number(form.get('amount')))
          if (
            !Number.isSafeInteger(amount) ||
            amount <= 0 ||
            amount > 2147483647
          )
            throw new Error(t('Invalid amount'))
          const reclaim = form.get('direction') === 'subtract'
          if (
            !props.admin &&
            amount > (reclaim ? (account?.quota ?? 0) : (props.available ?? 0))
          )
            throw new Error(t('Insufficient available quota'))
          if (props.admin)
            return request('post', '/api/user/manage', {
              id: account?.id,
              action: 'add_quota',
              mode: reclaim ? 'subtract' : 'add',
              value: amount,
            })
          return request('post', `/api/agents/customers/${account?.id}/quota`, {
            amount: reclaim ? -amount : amount,
            request_key: key,
          })
        }
        case 'pricing': {
          const ratesByGroup = collectGroupRates(
            adminGroups,
            (name, platform) => {
              if (!isGroupEnabled(name)) return undefined
              const value = adminValue(name, platform)
              if (!value.trim()) throw new Error(invalidRate(name))
              return { value, min: 0 }
            },
            invalidRate
          )
          const groups = Object.fromEntries(
            Object.entries(ratesByGroup).map(([name, cost]) => [name, { cost }])
          )
          return request('put', `/api/admin/agents/${account?.id}/pricing`, {
            groups,
          })
        }
      }
    },
    onError: showAgentActionError,
    onSuccess: () => {
      toast.success(t('Saved successfully'))
      setOpen(false)
      props.done()
    },
  })
  const title = {
    create: 'Create customer',
    pricing: 'Group pricing',
    balance: props.admin ? 'Adjust balance' : 'Allocate / reclaim',
    customer: 'Customer pricing',
  }[editor.kind]
  return (
    <Sheet
      open={open}
      onOpenChange={(next) => {
        if (!mutation.isPending) setOpen(next)
      }}
      onOpenChangeComplete={(next) => {
        if (!next) props.close()
      }}
    >
      <SheetContent className={sideDrawerContentClassName('sm:max-w-xl')}>
        <SheetHeader className={sideDrawerHeaderClassName('pe-12 sm:pe-12')}>
          <SheetTitle>
            {t(title)}
            {account && ` · ${account.username}`}
          </SheetTitle>
          {editor.kind === 'pricing' && (
            <SheetDescription>
              {t(
                'New group contracts start at the platform group rate. Saved rates change only when you edit the reseller contract.'
              )}
            </SheetDescription>
          )}
        </SheetHeader>
        <form
          id='agent-editor'
          className={sideDrawerFormClassName('gap-4')}
          onSubmit={(event) => {
            event.preventDefault()
            mutation.mutate(new FormData(event.currentTarget))
          }}
        >
          {editor.kind === 'create' && (
            <>
              <Label className='grid gap-2'>
                {t('Username')}
                <Input name='username' required maxLength={20} />
              </Label>
              <Label className='grid gap-2'>
                {t('Password')}
                <Input
                  name='password'
                  type='password'
                  required
                  minLength={8}
                  maxLength={20}
                  autoComplete='new-password'
                />
              </Label>
            </>
          )}
          {(editor.kind === 'create' || editor.kind === 'customer') && (
            <div className='grid gap-2'>
              <p className='text-sm font-medium'>{t('User group')}</p>
              <GroupPicker
                value={selectedGroup}
                options={props.groupOptions}
                label={t('User group')}
                onChange={setSelectedGroup}
                disabled={!props.profile || mutation.isPending}
              />
            </div>
          )}
          {editor.kind === 'customer' && (
            <>
              <p className='text-muted-foreground text-xs'>
                {t(
                  'Leave a customer rate blank to use the user group rate, or the contract rate when none is set.'
                )}
              </p>
              <PaginatedGroups
                groups={customerGroups}
                keywords={([name]) => name}
              >
                {(visible) => (
                  <div className='border-border divide-border/70 divide-y rounded-xl border px-3'>
                    {visible.map(([name, policy]) => {
                      const groupRate = inheritedRates?.[name]
                      const inheritsUserGroup =
                        typeof groupRate === 'number' &&
                        Object.hasOwn(props.profile?.public_groups ?? {}, name)
                      const inheritedRate = inheritsUserGroup
                        ? Math.max(policy.cost, groupRate)
                        : policy.cost
                      const input = customerInput(name, policy)
                      const customized = input.value.trim() !== ''
                      let rateSource = t('Inherited from contract')
                      let rateBadgeClass = 'text-muted-foreground'
                      if (customized) {
                        rateSource = t('Customized')
                        rateBadgeClass =
                          'bg-emerald-500/15 text-emerald-800 dark:text-emerald-300'
                      } else if (inheritsUserGroup) {
                        rateSource = t('Inherited from user group')
                        rateBadgeClass =
                          'border-blue-500/25 bg-blue-500/10 text-blue-800 dark:border-blue-400/35 dark:bg-blue-400/15 dark:text-blue-300'
                      }
                      return (
                        <div
                          key={name}
                          className='flex min-w-0 items-center justify-between gap-4 py-3'
                        >
                          <Label
                            htmlFor={`retail:${name}`}
                            className='grid min-w-0 gap-1'
                          >
                            <span className='flex flex-wrap items-center gap-2'>
                              <span className='font-medium break-all'>
                                {name}
                              </span>
                              <Badge
                                variant={customized ? 'secondary' : 'outline'}
                                className={rateBadgeClass}
                              >
                                {rateSource}
                              </Badge>
                            </span>
                            <small className='text-muted-foreground font-normal'>
                              {t('Minimum customer rate: {{rate}}×', {
                                rate: policy.cost,
                              })}
                            </small>
                          </Label>
                          <RatioInput
                            className='w-28 shrink-0 font-mono tabular-nums'
                            id={`retail:${name}`}
                            label={name}
                            name={`retail:${name}`}
                            min={policy.cost}
                            max={1000}
                            inherited={inheritedRate}
                            value={input.value}
                            onValueChange={(value) => writeRate(name, value)}
                          />
                        </div>
                      )
                    })}
                  </div>
                )}
              </PaginatedGroups>
            </>
          )}
          {editor.kind === 'balance' && (
            <>
              {!props.admin && (
                <div className='bg-muted/50 grid gap-2 rounded-lg p-3 text-sm'>
                  <div className='flex justify-between gap-3'>
                    <span>{t('Available allocation balance')}</span>
                    <strong className='font-mono'>
                      {props.available == null
                        ? '—'
                        : formatLogQuota(props.available)}
                    </strong>
                  </div>
                  <div className='flex justify-between gap-3'>
                    <span>{t('Customer balance')}</span>
                    <strong className='font-mono'>
                      {formatLogQuota(account?.quota ?? 0)}
                    </strong>
                  </div>
                </div>
              )}
              <Label className='grid gap-2'>
                {t('Amount')} ({getCurrencyLabel()})
                <Input
                  name='amount'
                  type='number'
                  min='0.000001'
                  step='any'
                  required
                />
              </Label>
              <Label className='grid gap-2'>
                {t('Operation')}
                <select
                  className='bg-background rounded-md border p-2'
                  name='direction'
                  defaultValue={editor.direction ?? 'add'}
                >
                  <option
                    value='add'
                    disabled={!props.admin && account?.status !== 1}
                  >
                    {t(props.admin ? 'Add quota' : 'Allocate quota')}
                  </option>
                  <option value='subtract'>
                    {t(props.admin ? 'Deduct quota' : 'Reclaim quota')}
                  </option>
                </select>
              </Label>
            </>
          )}
          {editor.kind === 'pricing' && (
            <>
              {pricing.isLoading && <p role='status'>{t('Loading...')}</p>}
              {pricing.error && (
                <p role='alert' className='text-destructive'>
                  {pricing.error.message}
                </p>
              )}
              {pricing.data && (
                <PaginatedGroups
                  groups={adminGroups}
                  keywords={([name]) => name}
                >
                  {(visible) => (
                    <div className='border-border divide-border/70 divide-y rounded-xl border px-3'>
                      {visible.map(([name, platform]) => {
                        const active = isGroupEnabled(name)
                        return (
                          <div
                            key={name}
                            className='flex flex-wrap items-center justify-between gap-3 py-3'
                          >
                            <label className='flex min-w-0 items-center gap-3 text-sm font-medium'>
                              <input
                                type='checkbox'
                                className='accent-primary size-4 shrink-0'
                                checked={active}
                                onChange={(event) =>
                                  setEnabled((current) => ({
                                    ...current,
                                    [name]: event.target.checked,
                                  }))
                                }
                              />
                              <span className='break-all'>{name}</span>
                            </label>
                            {active && (
                              <div className='flex items-center gap-2'>
                                <Label
                                  htmlFor={`cost:${name}`}
                                  className='text-xs'
                                >
                                  {t('Contract rate')}
                                </Label>
                                <RatioInput
                                  className='w-28 font-mono tabular-nums'
                                  id={`cost:${name}`}
                                  label={`${t('Contract rate')} · ${name}`}
                                  name={`cost:${name}`}
                                  min={0}
                                  max={1000}
                                  required
                                  value={adminValue(name, platform)}
                                  onValueChange={(value) =>
                                    writeRate(name, value)
                                  }
                                />
                              </div>
                            )}
                          </div>
                        )
                      })}
                    </div>
                  )}
                </PaginatedGroups>
              )}
            </>
          )}
          {editor.kind === 'create' &&
            props.profile &&
            !props.profile.default_group_available && (
              <p role='alert' className='text-destructive text-sm'>
                {t(
                  'The platform must authorize your default group before you can create customers.'
                )}
              </p>
            )}
        </form>
        <SheetFooter className={sideDrawerFooterClassName()}>
          <Button
            type='button'
            variant='outline'
            disabled={mutation.isPending}
            onClick={() => setOpen(false)}
          >
            {t('Cancel')}
          </Button>
          <Button
            type='submit'
            form='agent-editor'
            disabled={
              mutation.isPending ||
              (editor.kind === 'pricing' && !pricing.data) ||
              ((editor.kind === 'create' || editor.kind === 'customer') &&
                !props.profile) ||
              (editor.kind === 'create' &&
                !props.profile?.default_group_available)
            }
          >
            {t('Save')}
          </Button>
        </SheetFooter>
      </SheetContent>
    </Sheet>
  )
}
