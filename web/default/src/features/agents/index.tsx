import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import {
  ArrowRight,
  Building2,
  UserRoundPen,
  Pencil,
  Plus,
  ReceiptText,
  Search,
  Tags,
  Users,
  Wallet,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { useAuthStore } from '@/stores/auth-store'
import { getCurrencyLabel } from '@/lib/currency'
import { formatLogQuota, parseQuotaFromDollars } from '@/lib/format'
import { isAdminRole } from '@/lib/roles'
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
import { ManagedAccountDrawer } from '@/features/users/components/managed-account-drawer'
import { AgentPage } from './agent-page'
import { request, showAgentActionError } from './api'
import { CustomerBatchGroupDialog } from './customer-batch-group-dialog'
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
  | { kind: 'pricing' | 'balance' | 'customer'; account: Account }

export type OrganizationSection = 'overview' | 'customers' | 'pricing'

export function AgentCenter({
  section = 'overview',
}: { section?: OrganizationSection } = {}) {
  const { t } = useTranslation()
  const user = useAuthStore((state) => state.auth.user)
  const admin = isAdminRole(user?.role)
  const overview = !admin && section === 'overview'
  const pricingView = section === 'pricing'
  const [page, setPage] = useState(1)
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
    page_size: overview ? '1' : '20',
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
          overview: 'Organization overview',
          customers: 'Customer management',
          pricing: 'Pricing management',
        } as const
      )[section]
  const description = admin
    ? 'Configure contract rates and allocation balances for resellers.'
    : (
        {
          overview:
            'Manage your customer accounts, pricing, and reconciliation from one place.',
          customers: 'Allocate quota and manage access for your customers.',
          pricing:
            'Customer rates cannot be lower than the contract rate for each authorized group.',
        } as const
      )[section]
  const pageCount = Math.max(1, Math.ceil((accounts.data?.total ?? 0) / 20))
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
  const canSelect = !admin && !overview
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
  const selectClass = 'bg-background h-9 rounded-md border px-2 text-sm'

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
    <AgentPage>
      <header className='border-border/70 bg-muted/25 flex flex-wrap items-center justify-between gap-4 rounded-2xl border px-4 py-3 sm:px-5'>
        <div className='flex items-center gap-3'>
          <span className='bg-background text-foreground ring-border flex size-10 shrink-0 items-center justify-center rounded-xl ring-1'>
            {pricingView ? (
              <Tags className='size-5' aria-hidden='true' />
            ) : admin || overview ? (
              <Building2 className='size-5' aria-hidden='true' />
            ) : (
              <Users className='size-5' aria-hidden='true' />
            )}
          </span>
          <div>
            <h1
              id='agent-page-title'
              className='text-2xl font-semibold tracking-tight'
            >
              {t(title)}
            </h1>
            <p className='text-muted-foreground mt-1 text-sm'>
              {t(description)}
            </p>
          </div>
        </div>
        {!admin && section === 'customers' && (
          <Button size='lg' onClick={() => setEditor({ kind: 'create' })}>
            <Plus aria-hidden='true' />
            {t('Create customer')}
          </Button>
        )}
      </header>
      {profile.error && (
        <p role='alert' className='text-destructive text-sm'>
          {profile.error.message}
        </p>
      )}
      {overview ? (
        <>
          <div className='grid gap-3 @xl/content:grid-cols-3'>
            {[
              {
                label: 'Available allocation balance',
                Icon: Wallet,
                value: profile.data ? formatLogQuota(profile.data.quota) : '—',
                accent: true,
              },
              {
                label: 'My customers',
                Icon: Users,
                value: accounts.data?.total ?? '—',
              },
              {
                label: 'Authorized groups',
                Icon: Tags,
                value: profile.data ? contractGroups.length : '—',
              },
            ].map(({ label, Icon, value, accent }) => (
              <Card
                key={label}
                className={
                  accent ? 'border-primary/20 bg-primary/5' : 'shadow-none'
                }
              >
                <CardContent className='flex items-center gap-4 py-2'>
                  <span className='bg-background text-foreground ring-border flex size-10 shrink-0 items-center justify-center rounded-xl ring-1'>
                    <Icon className='size-[18px]' aria-hidden='true' />
                  </span>
                  <div className='min-w-0'>
                    <p className='text-muted-foreground text-sm'>{t(label)}</p>
                    <p className='mt-1 text-2xl font-semibold tracking-tight tabular-nums'>
                      {value}
                    </p>
                  </div>
                </CardContent>
              </Card>
            ))}
          </div>
          {accounts.error && (
            <p role='alert' className='text-destructive text-sm'>
              {accounts.error.message}
            </p>
          )}
          <Card className='shadow-none'>
            <CardHeader className='flex flex-wrap items-center justify-between gap-3'>
              <CardTitle>{t('Group pricing')}</CardTitle>
              <Link
                to='/agents/$section'
                params={{ section: 'billing' }}
                className='border-border bg-background hover:bg-muted focus-visible:ring-ring inline-flex h-8 items-center gap-2 rounded-lg border px-3 text-sm font-medium focus-visible:ring-2'
              >
                {t('Platform reconciliation')}
                <ArrowRight className='size-4' aria-hidden='true' />
              </Link>
            </CardHeader>
            <CardContent>
              {profile.isLoading ? (
                <p role='status' className='text-muted-foreground text-sm'>
                  {t('Loading...')}
                </p>
              ) : (
                profile.data && (
                  <PaginatedGroups
                    groups={contractGroups}
                    pageSize={5}
                    keywords={([name]) => name}
                  >
                    {(visible) => (
                      <Table>
                        <TableHeader className='bg-muted/40'>
                          <TableRow>
                            <TableHead>{t('Group')}</TableHead>
                            <TableHead className='text-end'>
                              {t('Contract rate')}
                            </TableHead>
                          </TableRow>
                        </TableHeader>
                        <TableBody>
                          {visible.map(([name, policy]) => (
                            <TableRow key={name}>
                              <TableCell className='font-medium'>
                                {name}
                                {name === profile.data?.default_group && (
                                  <Badge variant='secondary' className='ms-2'>
                                    {t('Default')}
                                  </Badge>
                                )}
                              </TableCell>
                              <TableCell className='text-end font-mono tabular-nums'>
                                {policy.cost}×
                              </TableCell>
                            </TableRow>
                          ))}
                        </TableBody>
                      </Table>
                    )}
                  </PaginatedGroups>
                )
              )}
            </CardContent>
          </Card>
        </>
      ) : (
        <Card className='gap-3 shadow-none'>
          {admin && (
            <CardHeader className='flex items-center justify-between gap-3'>
              <CardTitle>{t('Users')}</CardTitle>
              {accounts.data && (
                <Badge variant='secondary'>{accounts.data.total}</Badge>
              )}
            </CardHeader>
          )}
          {!admin && !pricingView && (
            <CardHeader className='gap-3'>
              <div className='flex flex-wrap items-center justify-between gap-2'>
                <div className='flex items-center gap-2'>
                  <CardTitle>{t('My customers')}</CardTitle>
                  {accounts.data && (
                    <Badge variant='secondary'>{accounts.data.total}</Badge>
                  )}
                </div>
                <p className='bg-muted/60 text-muted-foreground rounded-lg px-2.5 py-1 text-xs'>
                  {t('Available allocation balance')}:{' '}
                  <strong className='text-foreground font-mono tabular-nums'>
                    {profile.data ? formatLogQuota(profile.data.quota) : '—'}
                  </strong>
                </p>
              </div>
              <div className='flex flex-wrap items-center gap-2'>
                {customerSearch}
                <select
                  className={selectClass}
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
          <CardContent>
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
            <Table aria-busy={accounts.isFetching || batchGroup.isPending}>
              <TableHeader className='bg-muted/40'>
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
                  <TableHead>
                    {t(pricingView ? 'Customer' : 'Username')}
                  </TableHead>
                  {!pricingView && <TableHead>{t('Status')}</TableHead>}
                  <TableHead>{t(admin ? 'Group' : 'User group')}</TableHead>
                  {!pricingView && <TableHead>{t('Balance')}</TableHead>}
                  {!admin && (
                    <TableHead>{t('Pricing configuration')}</TableHead>
                  )}
                  <TableHead className='text-end'>{t('Actions')}</TableHead>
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
                            className='bg-muted text-foreground flex size-8 shrink-0 items-center justify-center rounded-lg text-xs font-semibold'
                          >
                            {Array.from(
                              row.display_name || row.username
                            )[0]?.toUpperCase()}
                          </span>
                          <div>
                            <p className='font-medium'>
                              {row.display_name || row.username}
                            </p>
                            {(admin ||
                              (row.display_name &&
                                row.display_name !== row.username)) && (
                              <p className='text-muted-foreground text-xs'>
                                {[
                                  row.display_name &&
                                    row.display_name !== row.username &&
                                    row.username,
                                  admin && `#${row.id}`,
                                ]
                                  .filter(Boolean)
                                  .join(' · ')}
                              </p>
                            )}
                          </div>
                        </div>
                      </TableCell>
                      {!pricingView && (
                        <TableCell>
                          <Badge
                            variant={row.status === 1 ? 'secondary' : 'outline'}
                          >
                            {t(row.status === 1 ? 'Enabled' : 'Disabled')}
                          </Badge>
                        </TableCell>
                      )}
                      <TableCell>
                        <div className='flex items-center gap-1.5'>
                          <Badge
                            variant={
                              organizationGroup ? 'secondary' : 'outline'
                            }
                            title={organizationGroup?.name}
                            className='max-w-40'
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
                      {!pricingView && (
                        <TableCell className='font-mono tabular-nums'>
                          {formatLogQuota(row.quota)}
                          {(row.agent_held_quota ?? 0) > 0 && (
                            <p className='text-muted-foreground text-xs'>
                              {t('Reserved quota')}:{' '}
                              {formatLogQuota(row.agent_held_quota ?? 0)}
                            </p>
                          )}
                        </TableCell>
                      )}
                      {!admin && (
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
                      <TableCell>
                        <div className='flex justify-end gap-2'>
                          {!admin && section === 'customers' && (
                            <Button
                              type='button'
                              size='sm'
                              variant='outline'
                              onClick={() => setEditingAccount(row)}
                            >
                              <UserRoundPen aria-hidden='true' />
                              {t('Edit customer account')}
                            </Button>
                          )}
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
                                admin ? 'Adjust balance' : 'Allocate / reclaim'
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
            {pageCount > 1 && (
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
      )}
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
          const status = Number(form.get('status'))
          const patch = {
            ...(user_group !== (account?.user_group ?? '') && { user_group }),
            ...(status !== account?.status && { status }),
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
              <Label className='grid gap-2'>
                {t('Status')}
                <select
                  className='bg-background rounded-md border p-2'
                  name='status'
                  defaultValue={account?.status}
                >
                  <option value={1}>{t('Enabled')}</option>
                  <option value={2}>{t('Disabled')}</option>
                </select>
              </Label>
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
                        <Label
                          key={name}
                          className='flex min-w-0 items-center justify-between gap-4 py-3'
                        >
                          <span className='min-w-0'>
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
                          </span>
                          <Input
                            className='w-28 shrink-0 font-mono tabular-nums'
                            type='number'
                            name={`retail:${name}`}
                            min={policy.cost}
                            max={1000}
                            step='any'
                            placeholder={String(inheritedRate)}
                            value={input.value}
                            onChange={(event) =>
                              writeRate(name, event.target.value)
                            }
                          />
                        </Label>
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
                >
                  <option value='add'>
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
                              <Label className='flex items-center gap-2 text-xs'>
                                {t('Contract rate')}
                                <Input
                                  className='w-24 font-mono tabular-nums'
                                  name={`cost:${name}`}
                                  type='number'
                                  min={0}
                                  max={1000}
                                  step='any'
                                  required
                                  value={adminValue(name, platform)}
                                  onChange={(event) =>
                                    writeRate(name, event.target.value)
                                  }
                                />
                              </Label>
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
