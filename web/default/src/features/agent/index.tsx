import { useCallback, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  Add01Icon,
  Analytics01Icon,
  Cancel01Icon,
  UserGroupIcon,
  Wallet02Icon,
} from '@hugeicons/core-free-icons'
import { HugeiconsIcon } from '@hugeicons/react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { formatNumber, formatQuota } from '@/lib/format'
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
import { Button } from '@/components/ui/button'
import { Spinner } from '@/components/ui/spinner'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { SectionPageLayout } from '@/components/layout'
import {
  deleteAgentCustomer,
  getAgentProfile,
  getAgentStatistics,
  type AgentCustomer,
} from './api'
import {
  AgentCustomerDrawer,
  type AgentCustomerDrawerMode,
} from './customer-drawer'
import { AgentCustomerTable } from './customer-table'
import { AgentLedgerTable } from './ledger-table'

type AgentView = 'customers' | 'ledger'
type DrawerState = {
  mode: AgentCustomerDrawerMode
  customer?: AgentCustomer
}

export function AgentCenter() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [view, setView] = useState<AgentView>('customers')
  const [drawer, setDrawer] = useState<DrawerState | null>(null)
  const [deleteCustomer, setDeleteCustomer] = useState<AgentCustomer | null>(
    null
  )
  const profile = useQuery({
    queryKey: ['agent-profile'],
    queryFn: getAgentProfile,
  })
  const statistics = useQuery({
    queryKey: ['agent-statistics', 'month'],
    queryFn: () => getAgentStatistics('month', 1, 1),
  })
  const remove = useMutation({
    mutationFn: (customer: AgentCustomer) => deleteAgentCustomer(customer.id),
    onSuccess: (response) => {
      if (!response.success) return toast.error(response.message)
      queryClient.invalidateQueries({ queryKey: ['agent-customers'] })
      queryClient.invalidateQueries({ queryKey: ['agent-profile'] })
      queryClient.invalidateQueries({ queryKey: ['agent-ledger'] })
      setDeleteCustomer(null)
      toast.success(t('Customer deleted'))
    },
  })
  const openDrawer = useCallback(
    (
      mode: Exclude<AgentCustomerDrawerMode, 'create'>,
      customer: AgentCustomer
    ) => setDrawer({ mode, customer }),
    []
  )
  const requestDelete = useCallback(
    (customer: AgentCustomer) => setDeleteCustomer(customer),
    []
  )
  const groupLimits = profile.data?.data?.group_ratios ?? {}
  const summary = statistics.data?.data?.summary

  return (
    <>
      <SectionPageLayout fixedContent>
        <SectionPageLayout.Title>{t('Agent Center')}</SectionPageLayout.Title>
        <SectionPageLayout.Actions>
          {view === 'customers' && (
            <Button size='sm' onClick={() => setDrawer({ mode: 'create' })}>
              <HugeiconsIcon icon={Add01Icon} data-icon='inline-start' />
              {t('Create customer')}
            </Button>
          )}
        </SectionPageLayout.Actions>
        <SectionPageLayout.Content>
          <Tabs
            value={view}
            onValueChange={(value) => setView(value as AgentView)}
            className='flex h-full min-h-0 flex-col gap-4'
          >
            <TabsList className='w-fit'>
              <TabsTrigger value='customers'>{t('My customers')}</TabsTrigger>
              <TabsTrigger value='ledger'>{t('Quota ledger')}</TabsTrigger>
            </TabsList>
            <TabsContent
              value='customers'
              className='flex min-h-0 flex-1 flex-col gap-4'
            >
              <AgentSummaryStrip
                balance={profile.data?.data?.quota ?? 0}
                customerCount={profile.data?.data?.customer_count ?? 0}
                groupCount={Object.keys(groupLimits).length}
                monthlyQuota={summary?.quota ?? 0}
                loading={profile.isLoading}
              />
              <div className='min-h-0 flex-1'>
                <AgentCustomerTable
                  onDelete={requestDelete}
                  onOpenDrawer={openDrawer}
                />
              </div>
            </TabsContent>
            <TabsContent value='ledger' className='min-h-0 flex-1'>
              <AgentLedgerTable />
            </TabsContent>
          </Tabs>
        </SectionPageLayout.Content>
      </SectionPageLayout>

      {drawer && (
        <AgentCustomerDrawer
          key={`${drawer.mode}-${drawer.customer?.id ?? 'new'}`}
          open
          mode={drawer.mode}
          customer={drawer.customer}
          groupLimits={groupLimits}
          onOpenChange={(open) => !open && setDrawer(null)}
        />
      )}
      <DeleteCustomerDialog
        customer={deleteCustomer}
        pending={remove.isPending}
        onOpenChange={(open) => !open && setDeleteCustomer(null)}
        onDelete={() => deleteCustomer && remove.mutate(deleteCustomer)}
      />
    </>
  )
}

function AgentSummaryStrip({
  balance,
  customerCount,
  groupCount,
  monthlyQuota,
  loading,
}: {
  balance: number
  customerCount: number
  groupCount: number
  monthlyQuota: number
  loading: boolean
}) {
  const { t } = useTranslation()
  const metrics = [
    {
      label: t('Available balance'),
      value: formatQuota(balance),
      icon: Wallet02Icon,
    },
    {
      label: t('Customers'),
      value: formatNumber(customerCount),
      icon: UserGroupIcon,
    },
    {
      label: t('Pricing groups'),
      value: formatNumber(groupCount),
      icon: Analytics01Icon,
    },
    {
      label: t('Monthly consumption'),
      value: formatQuota(monthlyQuota),
      icon: Analytics01Icon,
    },
  ]

  return (
    <div className='grid shrink-0 overflow-hidden rounded-lg border sm:grid-cols-2 xl:grid-cols-4'>
      {metrics.map((metric, index) => (
        <div
          key={metric.label}
          className='flex min-w-0 items-center gap-3 border-b p-3 last:border-b-0 xl:border-r xl:border-b-0 xl:last:border-r-0 sm:[&:nth-child(n+3)]:border-b-0 sm:[&:nth-child(odd)]:border-r'
        >
          <span className='bg-muted text-muted-foreground flex size-8 shrink-0 items-center justify-center rounded-md'>
            <HugeiconsIcon icon={metric.icon} />
          </span>
          <div className='min-w-0'>
            <p className='text-muted-foreground truncate text-xs'>
              {metric.label}
            </p>
            <p className='truncate text-base font-semibold tabular-nums'>
              {loading && index < 3 ? '-' : metric.value}
            </p>
          </div>
        </div>
      ))}
    </div>
  )
}

function DeleteCustomerDialog({
  customer,
  pending,
  onOpenChange,
  onDelete,
}: {
  customer: AgentCustomer | null
  pending: boolean
  onOpenChange: (open: boolean) => void
  onDelete: () => void
}) {
  const { t } = useTranslation()
  return (
    <AlertDialog open={customer !== null} onOpenChange={onOpenChange}>
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>{t('Delete customer')}</AlertDialogTitle>
          <AlertDialogDescription>
            {t(
              'This permanently deletes the customer and API keys. This action cannot be undone.'
            )}{' '}
            {customer?.username}
          </AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel>{t('Cancel')}</AlertDialogCancel>
          <AlertDialogAction
            variant='destructive'
            disabled={pending}
            onClick={onDelete}
          >
            {pending ? (
              <Spinner data-icon='inline-start' />
            ) : (
              <HugeiconsIcon icon={Cancel01Icon} data-icon='inline-start' />
            )}
            {t('Delete')}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  )
}
