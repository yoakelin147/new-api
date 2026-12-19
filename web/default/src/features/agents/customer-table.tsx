import { useMutation } from '@tanstack/react-query'
import {
  ArrowDown,
  ArrowUp,
  ChevronsUpDown,
  Ellipsis,
  Pencil,
  Power,
  PowerOff,
  RotateCcw,
  SlidersHorizontal,
  Tags,
  Undo2,
  Wallet,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { formatLogQuota, formatQuota } from '@/lib/format'
import { cn } from '@/lib/utils'
import { Button } from '@/components/ui/button'
import {
  DropdownMenu,
  DropdownMenuCheckboxItem,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { Progress } from '@/components/ui/progress'
import { ConfirmDialog } from '@/components/confirm-dialog'
import { request, showAgentActionError } from './api'

export type CustomerSort = {
  field: 'username' | 'quota' | 'last_login_at'
  order: 'asc' | 'desc'
}
type CustomerColumns = Record<
  'status' | 'group' | 'pricing' | 'lastLogin',
  boolean
>

type Customer = {
  id: string | number
  username: string
  status: number
  can_enable?: boolean
  quota: number
  used_quota?: number
  agent_held_quota?: number
  group_ratios?: Record<string, number>
}
export type CustomerAction = 'enable' | 'disable' | 'inherit'

export function CustomerColumnMenu(props: {
  columns: CustomerColumns
  onChange: (next: CustomerColumns) => void
}) {
  const { t } = useTranslation()
  const labels = {
    status: t('Status'),
    group: t('User group'),
    pricing: t('Pricing configuration'),
    lastLogin: t('Last Login'),
  }
  return (
    <DropdownMenu>
      <DropdownMenuTrigger
        render={<Button variant='outline' aria-label={t('Toggle columns')} />}
      >
        <SlidersHorizontal aria-hidden='true' />
        {t('View')}
      </DropdownMenuTrigger>
      <DropdownMenuContent align='end'>
        {(Object.keys(labels) as Array<keyof CustomerColumns>).map((key) => (
          <DropdownMenuCheckboxItem
            key={key}
            checked={props.columns[key]}
            onCheckedChange={(checked) =>
              props.onChange({ ...props.columns, [key]: checked })
            }
          >
            {labels[key]}
          </DropdownMenuCheckboxItem>
        ))}
      </DropdownMenuContent>
    </DropdownMenu>
  )
}

export function CustomerSortButton(props: {
  field: CustomerSort['field']
  label: string
  sort?: CustomerSort
  onSort: (sort: CustomerSort) => void
}) {
  const active = props.sort?.field === props.field
  const asc = active && props.sort?.order === 'asc'
  let Icon = ChevronsUpDown
  if (active) Icon = asc ? ArrowUp : ArrowDown
  return (
    <Button
      size='sm'
      variant='ghost'
      className='-ms-2'
      onClick={() =>
        props.onSort({ field: props.field, order: asc ? 'desc' : 'asc' })
      }
    >
      {props.label}
      <Icon
        aria-hidden='true'
        className={cn(!active && 'text-muted-foreground')}
      />
    </Button>
  )
}

export function CustomerBalance({ row }: { row: Customer }) {
  const { t } = useTranslation()
  const used = row.used_quota ?? 0
  const total = used + row.quota
  const percent =
    total > 0 ? Math.min(100, Math.max(0, (row.quota / total) * 100)) : 0
  const label = `${t('Remaining')}: ${formatLogQuota(row.quota)} · ${t('Used')}: ${formatLogQuota(used)} · ${t('Total')}: ${formatLogQuota(total)}`
  return (
    <div className='grid max-w-60 min-w-36 gap-1.5 tabular-nums' title={label}>
      <div className='flex items-baseline justify-between gap-3'>
        <span
          className={cn('font-medium', row.quota <= 0 && 'text-destructive')}
        >
          {formatQuota(row.quota)}
        </span>
        <span className='text-muted-foreground'>{formatQuota(total)}</span>
      </div>
      <Progress
        value={percent}
        aria-label={label}
        className={cn(
          '[&_[data-slot=progress-indicator]]:bg-emerald-500',
          percent <= 30 && '[&_[data-slot=progress-indicator]]:bg-amber-500',
          percent <= 10 && '[&_[data-slot=progress-indicator]]:bg-rose-500'
        )}
      />
      {!!row.agent_held_quota && (
        <span className='text-muted-foreground text-xs'>
          {t('Reserved quota')} · {formatLogQuota(row.agent_held_quota)}
        </span>
      )}
    </div>
  )
}

export function CustomerActions(props: {
  row: Customer
  busy: boolean
  onBalance: (direction: 'add' | 'subtract') => void
  onEdit: () => void
  onPricing: () => void
  onAction: (action: CustomerAction) => void
}) {
  const { t } = useTranslation()
  const row = props.row
  const enabled = row.status === 1
  const locked = !enabled && !row.can_enable
  const shortcut = (label: string) => ({
    className: 'hidden sm:inline-flex',
    title: label,
    'aria-label': `${label} · ${row.username}`,
  })
  return (
    <div className='flex items-center justify-end gap-0.5'>
      <Button
        variant='ghost'
        size='icon-sm'
        {...shortcut(t('Allocate quota'))}
        disabled={!enabled || props.busy}
        onClick={() => props.onBalance('add')}
      >
        <Wallet aria-hidden='true' />
      </Button>
      <Button
        variant='ghost'
        size='icon-sm'
        {...shortcut(t('Reclaim quota'))}
        disabled={row.quota <= 0 || props.busy}
        onClick={() => props.onBalance('subtract')}
      >
        <Undo2 aria-hidden='true' />
      </Button>
      <Button
        variant='ghost'
        size='icon-sm'
        {...shortcut(t('Edit customer account'))}
        disabled={props.busy}
        onClick={props.onEdit}
      >
        <Pencil aria-hidden='true' />
      </Button>
      <DropdownMenu>
        <DropdownMenuTrigger
          render={
            <Button
              variant='ghost'
              size='icon-sm'
              {...shortcut(t('More'))}
              disabled={props.busy}
              className='data-popup-open:bg-muted'
            />
          }
        >
          <Ellipsis aria-hidden='true' />
        </DropdownMenuTrigger>
        <DropdownMenuContent align='end' className='min-w-48'>
          <DropdownMenuItem
            className='sm:hidden'
            disabled={!enabled}
            onClick={() => props.onBalance('add')}
          >
            <Wallet aria-hidden='true' />
            {t('Allocate quota')}
          </DropdownMenuItem>
          <DropdownMenuItem
            className='sm:hidden'
            disabled={row.quota <= 0}
            onClick={() => props.onBalance('subtract')}
          >
            <Undo2 aria-hidden='true' />
            {t('Reclaim quota')}
          </DropdownMenuItem>
          <DropdownMenuItem className='sm:hidden' onClick={props.onEdit}>
            <Pencil aria-hidden='true' />
            {t('Edit customer account')}
          </DropdownMenuItem>
          <DropdownMenuSeparator className='sm:hidden' />
          <DropdownMenuItem
            disabled={!Object.keys(row.group_ratios ?? {}).length}
            onClick={() => props.onAction('inherit')}
          >
            <RotateCcw aria-hidden='true' />
            {t('Use group pricing')}
          </DropdownMenuItem>
          <DropdownMenuItem onClick={props.onPricing}>
            <Tags aria-hidden='true' />
            {t('Edit pricing')}
          </DropdownMenuItem>
          <DropdownMenuSeparator />
          {enabled ? (
            <DropdownMenuItem
              variant='destructive'
              onClick={() => props.onAction('disable')}
            >
              <PowerOff aria-hidden='true' />
              {t('Disable')}
            </DropdownMenuItem>
          ) : (
            <DropdownMenuItem
              disabled={locked}
              onClick={() => props.onAction('enable')}
            >
              <Power aria-hidden='true' />
              {locked
                ? t('Only the platform can enable this account')
                : t('Enable')}
            </DropdownMenuItem>
          )}
        </DropdownMenuContent>
      </DropdownMenu>
    </div>
  )
}

export function CustomerActionDialog(props: {
  row: Customer
  action: CustomerAction
  onClose: () => void
  onSuccess: () => void
  onRefresh: () => void
}) {
  const { t } = useTranslation()
  const { row, action } = props
  const labels = {
    enable: t('Enable'),
    disable: t('Disable'),
    inherit: t('Use group pricing'),
  }
  const descriptions = {
    disable: t(
      'This customer will lose access to the console and API. Their balance, keys and history will be retained.'
    ),
    enable: t(
      'This customer will regain access to the console and can use valid API keys again.'
    ),
    inherit: t(
      'Remove all personal rates for this customer and use their group rates. Contract rates apply where no group rate is set.'
    ),
  }
  const mutation = useMutation({
    mutationFn: () =>
      request(
        'patch',
        `/api/agents/customers/${row.id}`,
        action === 'inherit'
          ? { replace_group_ratios: true, group_ratios: {} }
          : { status: action === 'enable' ? 1 : 2, confirmed: true }
      ),
    retry: false,
    onSuccess: props.onSuccess,
    onError: (error: Error) => {
      showAgentActionError(error)
      props.onRefresh()
    },
  })
  return (
    <ConfirmDialog
      open
      onOpenChange={(open) => {
        if (!open && !mutation.isPending) props.onClose()
      }}
      title={
        <span className='break-all'>
          {labels[action]} · {row.username}
        </span>
      }
      desc={descriptions[action]}
      confirmText={labels[action]}
      destructive={action !== 'enable'}
      isLoading={mutation.isPending}
      handleConfirm={() => mutation.mutate()}
    />
  )
}
