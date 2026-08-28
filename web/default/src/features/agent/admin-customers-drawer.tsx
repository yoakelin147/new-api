import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Cancel01Icon, PencilEdit01Icon } from '@hugeicons/core-free-icons'
import { HugeiconsIcon } from '@hugeicons/react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { formatQuota, formatTimestamp } from '@/lib/format'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '@/components/ui/alert-dialog'
import { Field, FieldGroup, FieldLabel } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { Spinner } from '@/components/ui/spinner'
import {
  Sheet,
  SheetClose,
  SheetContent,
  SheetDescription,
  SheetFooter,
  SheetHeader,
  SheetTitle,
} from '@/components/ui/sheet'
import {
  SideDrawerSection,
  SideDrawerSectionHeader,
  sideDrawerContentClassName,
  sideDrawerFooterClassName,
  sideDrawerFormClassName,
  sideDrawerHeaderClassName,
} from '@/components/drawer-layout'
import {
  deleteAdminAgentCustomer,
  getAdminAgentCustomers,
  updateAdminAgentCustomer,
  type AgentCustomer,
} from './api'

const PAGE_SIZE = 10

interface AdminAgentCustomersDrawerProps {
  agentId: number
  agentName: string
  groupRatios: Record<string, number>
  open: boolean
  onOpenChange: (open: boolean) => void
}

export function AdminAgentCustomersDrawer({
  agentId,
  agentName,
  groupRatios,
  open,
  onOpenChange,
}: AdminAgentCustomersDrawerProps) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [page, setPage] = useState(1)
  const [keyword, setKeyword] = useState('')
  const [status, setStatus] = useState('')
  const [group, setGroup] = useState('')
  const [selected, setSelected] = useState<AgentCustomer | null>(null)
  const [deleteCustomer, setDeleteCustomer] = useState<AgentCustomer | null>(null)
  const query = useQuery({
    queryKey: ['admin-agent-customers', agentId, page, keyword, status, group],
    queryFn: () =>
      getAdminAgentCustomers(agentId, page, PAGE_SIZE, { keyword, status, group }),
    enabled: open,
    placeholderData: (previous) => previous,
  })
  const remove = useMutation({
    mutationFn: (customer: AgentCustomer) =>
      deleteAdminAgentCustomer(agentId, customer.id),
    onSuccess: (response) => {
      if (!response.success) return toast.error(response.message)
      queryClient.invalidateQueries({ queryKey: ['admin-agent-customers', agentId] })
      queryClient.invalidateQueries({ queryKey: ['admin-agents'] })
      toast.success(t('Customer deleted'))
    },
  })
  const items = query.data?.data?.items ?? []
  const total = query.data?.data?.total ?? 0
  const totalPages = Math.max(1, Math.ceil(total / PAGE_SIZE))

  return (
    <Sheet open={open} onOpenChange={onOpenChange}>
      <SheetContent className={sideDrawerContentClassName('sm:max-w-[760px]')}>
        <SheetHeader className={sideDrawerHeaderClassName()}>
          <SheetTitle>{selected ? t('Edit customer') : t('Agent customers')}</SheetTitle>
          <SheetDescription>
            {selected
              ? `${selected.username} · ${t('Managed by administrator')}`
              : agentName}
          </SheetDescription>
        </SheetHeader>
        {selected ? (
          <AdminCustomerEditPanel
            agentId={agentId}
            customer={selected}
            groupRatios={groupRatios}
            onClose={() => setSelected(null)}
          />
        ) : (
          <div className='flex min-h-0 flex-1 flex-col gap-3 overflow-hidden p-4'>
          <div className='flex flex-col gap-2 sm:flex-row'>
            <Input
              aria-label={t('Search customers')}
              placeholder={t('Search customers')}
              value={keyword}
              onChange={(event) => {
                setPage(1)
                setKeyword(event.target.value)
              }}
            />
            <NativeSelect
              aria-label={t('Status')}
              value={status}
              onChange={(event) => {
                setPage(1)
                setStatus(event.target.value)
              }}
            >
              <NativeSelectOption value=''>{t('All statuses')}</NativeSelectOption>
              <NativeSelectOption value='1'>{t('Enabled')}</NativeSelectOption>
              <NativeSelectOption value='2'>{t('Disabled')}</NativeSelectOption>
            </NativeSelect>
            <NativeSelect
              aria-label={t('Group')}
              value={group}
              onChange={(event) => {
                setPage(1)
                setGroup(event.target.value)
              }}
            >
              <NativeSelectOption value=''>{t('All groups')}</NativeSelectOption>
              {Object.keys(groupRatios).map((name) => (
                <NativeSelectOption key={name} value={name}>{name}</NativeSelectOption>
              ))}
            </NativeSelect>
          </div>
          <div className='min-h-0 flex-1 overflow-auto rounded-lg border'>
            {query.isLoading ? (
              <div className='flex justify-center p-12'><Spinner /></div>
            ) : items.length === 0 ? (
              <p className='text-muted-foreground p-10 text-center text-sm'>{t('No customers yet')}</p>
            ) : (
              <div className='divide-y'>
                {items.map((customer) => (
                  <div key={customer.id} className='flex items-center justify-between gap-3 p-4'>
                    <div className='min-w-0'>
                      <div className='flex flex-wrap items-center gap-2'>
                        <span className='truncate font-medium'>{customer.username}</span>
                        <Badge variant={customer.status === 1 ? 'secondary' : 'outline'}>
                          {customer.status === 1 ? t('Enabled') : t('Disabled')}
                        </Badge>
                      </div>
                      <p className='text-muted-foreground mt-1 truncate text-xs'>
                        {customer.display_name} · {customer.group} · {formatTimestamp(customer.created_at)}
                      </p>
                      <p className='text-muted-foreground mt-1 text-xs'>
                        {t('Remaining quota')}: {formatQuota(customer.quota)}
                      </p>
                    </div>
                    <div className='flex shrink-0 gap-1'>
                      <Button size='icon-sm' variant='ghost' aria-label={t('Edit customer')} onClick={() => setSelected(customer)}>
                        <HugeiconsIcon icon={PencilEdit01Icon} />
                      </Button>
                      <Button size='icon-sm' variant='ghost' aria-label={t('Delete customer')} onClick={() => setDeleteCustomer(customer)} disabled={remove.isPending}>
                        <HugeiconsIcon icon={Cancel01Icon} />
                      </Button>
                    </div>
                  </div>
                ))}
              </div>
            )}
          </div>
          <div className='flex items-center justify-between border-t pt-3'>
            <Button size='sm' variant='outline' disabled={page <= 1} onClick={() => setPage((value) => value - 1)}>{t('Previous page')}</Button>
            <span className='text-muted-foreground text-sm'>{page} / {totalPages}</span>
            <Button size='sm' variant='outline' disabled={page >= totalPages} onClick={() => setPage((value) => value + 1)}>{t('Next page')}</Button>
          </div>
          </div>
        )}
        <AlertDialog open={deleteCustomer !== null} onOpenChange={(value) => !value && setDeleteCustomer(null)}>
          <AlertDialogContent>
            <AlertDialogHeader>
              <AlertDialogTitle>{t('Delete customer')}</AlertDialogTitle>
              <AlertDialogDescription>
                {t('This permanently deletes the customer and API keys. This action cannot be undone.')}{' '}
                {deleteCustomer?.username}
              </AlertDialogDescription>
            </AlertDialogHeader>
            <AlertDialogFooter>
              <AlertDialogCancel>{t('Cancel')}</AlertDialogCancel>
              <AlertDialogAction
                variant='destructive'
                disabled={remove.isPending}
                onClick={() => {
                  if (!deleteCustomer) return
                  remove.mutate(deleteCustomer)
                  setDeleteCustomer(null)
                }}
              >
                {remove.isPending && <Spinner data-icon='inline-start' />}
                {t('Delete')}
              </AlertDialogAction>
            </AlertDialogFooter>
          </AlertDialogContent>
        </AlertDialog>
      </SheetContent>
    </Sheet>
  )
}

function AdminCustomerEditPanel({
  agentId,
  customer,
  groupRatios,
  onClose,
}: {
  agentId: number
  customer: AgentCustomer
  groupRatios: Record<string, number>
  onClose: () => void
}) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [displayName, setDisplayName] = useState(customer.display_name)
  const [status, setStatus] = useState(String(customer.status))
  const [group, setGroup] = useState(customer.group)
  const [password, setPassword] = useState('')
  const update = useMutation({
    mutationFn: () =>
      updateAdminAgentCustomer(agentId, customer.id, {
        display_name: displayName,
        status: Number(status),
        group,
        ...(password ? { password } : {}),
      }),
    onSuccess: (response) => {
      if (!response.success) return toast.error(response.message)
      queryClient.invalidateQueries({ queryKey: ['admin-agent-customers', agentId] })
      toast.success(t('Customer updated'))
      onClose()
    },
  })

  return (
    <>
      <form id='admin-agent-customer-edit' className={sideDrawerFormClassName()} onSubmit={(event) => { event.preventDefault(); update.mutate() }}>
          <SideDrawerSection>
            <SideDrawerSectionHeader title={t('Basic Information')} />
            <FieldGroup>
              <Field><FieldLabel>{t('Username')}</FieldLabel><Input value={customer.username} disabled /></Field>
              <Field><FieldLabel htmlFor='admin-agent-display-name'>{t('Display name')}</FieldLabel><Input id='admin-agent-display-name' value={displayName} onChange={(event) => setDisplayName(event.target.value)} /></Field>
              <Field><FieldLabel htmlFor='admin-agent-status'>{t('Status')}</FieldLabel><NativeSelect id='admin-agent-status' value={status} onChange={(event) => setStatus(event.target.value)}><NativeSelectOption value='1'>{t('Enabled')}</NativeSelectOption><NativeSelectOption value='2'>{t('Disabled')}</NativeSelectOption></NativeSelect></Field>
              <Field><FieldLabel htmlFor='admin-agent-group'>{t('Group')}</FieldLabel><NativeSelect id='admin-agent-group' value={group} onChange={(event) => setGroup(event.target.value)}>{Object.keys(groupRatios).map((name) => <NativeSelectOption key={name} value={name}>{name}</NativeSelectOption>)}</NativeSelect></Field>
              <Field><FieldLabel htmlFor='admin-agent-password'>{t('New password')}</FieldLabel><Input id='admin-agent-password' type='password' minLength={8} maxLength={20} value={password} onChange={(event) => setPassword(event.target.value)} /></Field>
            </FieldGroup>
          </SideDrawerSection>
      </form>
      <SheetFooter className={sideDrawerFooterClassName()}>
        <Button variant='outline' onClick={onClose}>{t('Back')}</Button>
        <SheetClose render={<Button variant='outline' />}>{t('Close')}</SheetClose>
        <Button form='admin-agent-customer-edit' type='submit' disabled={update.isPending || (password.length > 0 && password.length < 8)}>{update.isPending && <Spinner data-icon='inline-start' />}{t('Save changes')}</Button>
      </SheetFooter>
    </>
  )
}
