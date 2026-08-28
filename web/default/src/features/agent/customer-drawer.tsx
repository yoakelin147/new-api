import { useRef, useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import {
  Add01Icon,
  PencilEdit01Icon,
  Tick02Icon,
  Wallet02Icon,
} from '@hugeicons/core-free-icons'
import { HugeiconsIcon } from '@hugeicons/react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import {
  formatQuota,
  parseQuotaFromDollars,
  quotaUnitsToDollars,
} from '@/lib/format'
import { Button } from '@/components/ui/button'
import {
  Field,
  FieldDescription,
  FieldGroup,
  FieldLabel,
} from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import {
  Sheet,
  SheetClose,
  SheetContent,
  SheetDescription,
  SheetFooter,
  SheetHeader,
  SheetTitle,
} from '@/components/ui/sheet'
import { Spinner } from '@/components/ui/spinner'
import {
  SideDrawerSection,
  SideDrawerSectionHeader,
  sideDrawerContentClassName,
  sideDrawerFooterClassName,
  sideDrawerFormClassName,
  sideDrawerHeaderClassName,
} from '@/components/drawer-layout'
import {
  createAgentCustomer,
  transferAgentQuota,
  updateAgentCustomer,
  type AgentCustomer,
} from './api'
import {
  agentQuotaModeLabel,
  agentQuotaOperationForMode,
  canSubmitAgentQuotaAdjustment,
  quotaAfterAgentAdjustment,
  type AgentQuotaAdjustmentMode,
} from './quota-adjustment'

export type AgentCustomerDrawerMode = 'create' | 'edit' | 'quota'

interface AgentCustomerDrawerProps {
  customer?: AgentCustomer
  groupLimits: Record<string, number>
  mode: AgentCustomerDrawerMode
  onOpenChange: (open: boolean) => void
  open: boolean
}

function invalidateAgentCustomerData(
  queryClient: ReturnType<typeof useQueryClient>
) {
  queryClient.invalidateQueries({ queryKey: ['agent-customers'] })
  queryClient.invalidateQueries({ queryKey: ['agent-profile'] })
  queryClient.invalidateQueries({ queryKey: ['agent-ledger'] })
  queryClient.invalidateQueries({ queryKey: ['agent-statistics'] })
}

function ratioInputs(ratios: Record<string, number>) {
  return Object.fromEntries(
    Object.entries(ratios).map(([group, ratio]) => [group, String(ratio)])
  )
}

function parseRatios(ratios: Record<string, string>) {
  return Object.fromEntries(
    Object.entries(ratios).map(([group, ratio]) => [group, Number(ratio)])
  )
}

function ratiosAreInvalid(
  ratios: Record<string, string>,
  limits: Record<string, number>
) {
  return Object.entries(ratios).some(([group, value]) => {
    const ratio = Number(value)
    return (
      value.trim() === '' ||
      !Number.isFinite(ratio) ||
      ratio < (limits[group] ?? 0) ||
      ratio > 1000
    )
  })
}

function DrawerRatioFields({
  limits,
  ratios,
  setRatios,
}: {
  limits: Record<string, number>
  ratios: Record<string, string>
  setRatios: (ratios: Record<string, string>) => void
}) {
  const { t } = useTranslation()
  const [search, setSearch] = useState('')
  const visibleEntries = Object.entries(limits).filter(([group]) =>
    group.toLowerCase().includes(search.trim().toLowerCase())
  )
  return (
    <Field>
      <FieldLabel>{t('Group pricing')}</FieldLabel>
      <FieldDescription>
        {t(
          'Customer multipliers cannot be lower than the agent cost multiplier.'
        )}
      </FieldDescription>
      <Input
        aria-label={t('Search groups')}
        placeholder={t('Search groups')}
        value={search}
        onChange={(event) => setSearch(event.target.value)}
      />
      <FieldGroup className='grid max-h-72 grid-cols-1 overflow-y-auto pe-1 sm:grid-cols-2'>
        {visibleEntries.map(([group, limit]) => (
          <Field key={group}>
            <FieldLabel htmlFor={`agent-customer-ratio-${group}`}>
              <span>{group}</span>
              <span className='text-muted-foreground ms-auto font-normal'>
                ≥ {limit}
              </span>
            </FieldLabel>
            <Input
              id={`agent-customer-ratio-${group}`}
              type='number'
              min={limit}
              max='1000'
              step='0.01'
              value={ratios[group] ?? String(limit)}
              onChange={(event) =>
                setRatios({ ...ratios, [group]: event.target.value })
              }
            />
          </Field>
        ))}
      </FieldGroup>
    </Field>
  )
}

function CreateCustomerPanel({
  groupLimits,
  onClose,
}: {
  groupLimits: Record<string, number>
  onClose: () => void
}) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [form, setForm] = useState({
    username: '',
    password: '',
    display_name: '',
  })
  const [ratios, setRatios] = useState(() => ratioInputs(groupLimits))
  const create = useMutation({
    mutationFn: () =>
      createAgentCustomer({
        ...form,
        group: 'default',
        group_ratios: parseRatios(ratios),
      }),
    onSuccess: (response) => {
      if (!response.success) return toast.error(response.message)
      invalidateAgentCustomerData(queryClient)
      toast.success(t('Customer created'))
      onClose()
    },
  })
  const invalid =
    !form.username.trim() ||
    form.password.length < 8 ||
    ratiosAreInvalid(ratios, groupLimits)

  return (
    <>
      <form
        id='agent-create-customer-form'
        className={sideDrawerFormClassName()}
        onSubmit={(event) => {
          event.preventDefault()
          create.mutate()
        }}
      >
        <SideDrawerSection>
          <SideDrawerSectionHeader title={t('Basic Information')} />
          <FieldGroup>
            <Field>
              <FieldLabel htmlFor='agent-new-username'>
                {t('Username')}
              </FieldLabel>
              <Input
                id='agent-new-username'
                autoComplete='off'
                maxLength={20}
                value={form.username}
                onChange={(event) =>
                  setForm({ ...form, username: event.target.value })
                }
              />
            </Field>
            <Field>
              <FieldLabel htmlFor='agent-new-display-name'>
                {t('Display name')}
              </FieldLabel>
              <Input
                id='agent-new-display-name'
                maxLength={20}
                value={form.display_name}
                onChange={(event) =>
                  setForm({ ...form, display_name: event.target.value })
                }
              />
            </Field>
            <Field>
              <FieldLabel htmlFor='agent-new-password'>
                {t('Password')}
              </FieldLabel>
              <Input
                id='agent-new-password'
                type='password'
                minLength={8}
                maxLength={20}
                value={form.password}
                onChange={(event) =>
                  setForm({ ...form, password: event.target.value })
                }
              />
            </Field>
          </FieldGroup>
        </SideDrawerSection>
        <SideDrawerSection>
          <DrawerRatioFields
            limits={groupLimits}
            ratios={ratios}
            setRatios={setRatios}
          />
        </SideDrawerSection>
      </form>
      <SheetFooter className={sideDrawerFooterClassName()}>
        <SheetClose render={<Button variant='outline' />}>
          {t('Close')}
        </SheetClose>
        <Button
          form='agent-create-customer-form'
          type='submit'
          disabled={invalid || create.isPending}
        >
          {create.isPending ? (
            <Spinner data-icon='inline-start' />
          ) : (
            <HugeiconsIcon icon={Add01Icon} data-icon='inline-start' />
          )}
          {t('Create')}
        </Button>
      </SheetFooter>
    </>
  )
}

function EditCustomerPanel({
  customer,
  groupLimits,
  onClose,
}: {
  customer: AgentCustomer
  groupLimits: Record<string, number>
  onClose: () => void
}) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [displayName, setDisplayName] = useState(customer.display_name)
  const [password, setPassword] = useState('')
  const [status, setStatus] = useState(String(customer.status))
  const [ratios, setRatios] = useState(() => {
    const initial = ratioInputs(groupLimits)
    for (const group of Object.keys(groupLimits)) {
      if (customer.group_ratios?.[group] != null) {
        initial[group] = String(customer.group_ratios[group])
      }
    }
    return initial
  })
  const update = useMutation({
    mutationFn: () =>
      updateAgentCustomer(customer.id, {
        display_name: displayName,
        status: Number(status),
        group: 'default',
        ...(password ? { password } : {}),
        group_ratios: parseRatios(ratios),
      }),
    onSuccess: (response) => {
      if (!response.success) return toast.error(response.message)
      invalidateAgentCustomerData(queryClient)
      toast.success(t('Customer updated'))
      onClose()
    },
  })
  const invalid =
    (password.length > 0 && password.length < 8) ||
    ratiosAreInvalid(ratios, groupLimits)

  return (
    <>
      <form
        id='agent-edit-customer-form'
        className={sideDrawerFormClassName()}
        onSubmit={(event) => {
          event.preventDefault()
          update.mutate()
        }}
      >
        <SideDrawerSection>
          <SideDrawerSectionHeader
            title={t('Basic Information')}
            icon={<HugeiconsIcon icon={PencilEdit01Icon} />}
          />
          <FieldGroup>
            <Field>
              <FieldLabel htmlFor='agent-customer-username'>
                {t('Username')}
              </FieldLabel>
              <Input
                id='agent-customer-username'
                value={customer.username}
                disabled
              />
            </Field>
            <Field>
              <FieldLabel htmlFor='agent-customer-display-name'>
                {t('Display name')}
              </FieldLabel>
              <Input
                id='agent-customer-display-name'
                maxLength={20}
                value={displayName}
                onChange={(event) => setDisplayName(event.target.value)}
              />
            </Field>
            <Field>
              <FieldLabel htmlFor='agent-customer-status'>
                {t('Status')}
              </FieldLabel>
              <NativeSelect
                id='agent-customer-status'
                className='w-full'
                value={status}
                onChange={(event) => setStatus(event.target.value)}
              >
                <NativeSelectOption value='1'>
                  {t('Enabled')}
                </NativeSelectOption>
                <NativeSelectOption value='2'>
                  {t('Disabled')}
                </NativeSelectOption>
              </NativeSelect>
            </Field>
            <Field>
              <FieldLabel htmlFor='agent-customer-password'>
                {t('New password')}
              </FieldLabel>
              <Input
                id='agent-customer-password'
                type='password'
                minLength={8}
                maxLength={20}
                value={password}
                onChange={(event) => setPassword(event.target.value)}
              />
            </Field>
          </FieldGroup>
        </SideDrawerSection>
        <SideDrawerSection>
          <DrawerRatioFields
            limits={groupLimits}
            ratios={ratios}
            setRatios={setRatios}
          />
        </SideDrawerSection>
      </form>
      <SheetFooter className={sideDrawerFooterClassName()}>
        <SheetClose render={<Button variant='outline' />}>
          {t('Close')}
        </SheetClose>
        <Button
          form='agent-edit-customer-form'
          type='submit'
          disabled={invalid || update.isPending}
        >
          {update.isPending ? (
            <Spinner data-icon='inline-start' />
          ) : (
            <HugeiconsIcon icon={Tick02Icon} data-icon='inline-start' />
          )}
          {t('Save changes')}
        </Button>
      </SheetFooter>
    </>
  )
}

function CustomerQuotaPanel({
  customer,
  onClose,
}: {
  customer: AgentCustomer
  onClose: () => void
}) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [mode, setMode] = useState<AgentQuotaAdjustmentMode>('add')
  const [amount, setAmount] = useState('')
  const requestKeyRef = useRef('')
  const modeItems = [
    { label: t(agentQuotaModeLabel('add')), value: 'add' as const },
    { label: t(agentQuotaModeLabel('subtract')), value: 'subtract' as const },
    { label: t(agentQuotaModeLabel('override')), value: 'override' as const },
  ]
  const operation = agentQuotaOperationForMode(mode)
  const amountValue = Number(amount)
  const quotaAmount = parseQuotaFromDollars(
    Number.isFinite(amountValue) ? amountValue : 0
  )
  const amountEntered =
    amount.trim() !== '' && Number.isFinite(amountValue) && amountValue >= 0
  const canSubmit = canSubmitAgentQuotaAdjustment(
    customer.quota,
    quotaAmount,
    amountEntered,
    mode
  )
  let quotaPreview = `${t('Current quota')}: ${formatQuota(customer.quota)}`
  if (amountEntered) {
    if (mode === 'add') {
      quotaPreview += `  +${formatQuota(quotaAmount)} = ${formatQuota(quotaAfterAgentAdjustment(customer.quota, quotaAmount, mode))}`
    } else if (mode === 'subtract') {
      quotaPreview += `  -${formatQuota(quotaAmount)} = ${formatQuota(quotaAfterAgentAdjustment(customer.quota, quotaAmount, mode))}`
    } else {
      quotaPreview += ` → ${formatQuota(quotaAfterAgentAdjustment(customer.quota, quotaAmount, mode))}`
    }
  }
  const transfer = useMutation({
    mutationFn: (requestKey: string) =>
      transferAgentQuota(customer.id, {
        amount: quotaAmount,
        operation,
        request_key: requestKey,
      }),
    onSuccess: (response) => {
      if (!response.success) return toast.error(response.message)
      invalidateAgentCustomerData(queryClient)
      toast.success(t('Balance updated'))
      onClose()
    },
  })

  return (
    <>
      <form
        id='agent-customer-quota-form'
        className={sideDrawerFormClassName()}
        onSubmit={(event) => {
          event.preventDefault()
          if (!requestKeyRef.current) {
            requestKeyRef.current = crypto.randomUUID()
          }
          transfer.mutate(requestKeyRef.current)
        }}
      >
        <SideDrawerSection>
          <SideDrawerSectionHeader
            title={t('Customer balance')}
            icon={<HugeiconsIcon icon={Wallet02Icon} />}
          />
          <div className='bg-muted/50 flex items-center justify-between rounded-md p-4'>
            <span className='text-muted-foreground text-sm'>
              {customer.username}
            </span>
            <span className='text-lg font-semibold tabular-nums'>
              {formatQuota(customer.quota)}
            </span>
          </div>
        </SideDrawerSection>
        <SideDrawerSection>
          <FieldGroup>
            <Field>
              <FieldLabel>{t('Operation')}</FieldLabel>
              <Select
                items={modeItems}
                value={mode}
                onValueChange={(value) => {
                  if (value === null) return
                  setMode(value)
                  setAmount('')
                  requestKeyRef.current = ''
                }}
              >
                <SelectTrigger className='w-full'>
                  <SelectValue />
                </SelectTrigger>
                <SelectContent alignItemWithTrigger={false}>
                  <SelectGroup>
                    {modeItems.map((item) => (
                      <SelectItem key={item.value} value={item.value}>
                        {item.label}
                      </SelectItem>
                    ))}
                  </SelectGroup>
                </SelectContent>
              </Select>
            </Field>
            <Field>
              <div className='flex min-w-0 items-center justify-between gap-2'>
                <FieldLabel htmlFor='agent-customer-quota-amount'>
                  {t('Amount')}
                </FieldLabel>
                {mode === 'subtract' && (
                  <Button
                    type='button'
                    variant='outline'
                    size='sm'
                    disabled={customer.quota <= 0 || transfer.isPending}
                    onClick={() => {
                      setAmount(String(quotaUnitsToDollars(customer.quota)))
                      requestKeyRef.current = ''
                    }}
                  >
                    {t('Reclaim all')}
                  </Button>
                )}
              </div>
              <Input
                id='agent-customer-quota-amount'
                type='number'
                min='0'
                step='any'
                value={amount}
                onChange={(event) => {
                  setAmount(event.target.value)
                  requestKeyRef.current = ''
                }}
              />
              <FieldDescription>{quotaPreview}</FieldDescription>
            </Field>
          </FieldGroup>
        </SideDrawerSection>
      </form>
      <SheetFooter className={sideDrawerFooterClassName()}>
        <SheetClose render={<Button variant='outline' />}>
          {t('Close')}
        </SheetClose>
        <Button
          form='agent-customer-quota-form'
          type='submit'
          disabled={transfer.isPending || !canSubmit}
        >
          {transfer.isPending ? (
            <Spinner data-icon='inline-start' />
          ) : (
            <HugeiconsIcon icon={Wallet02Icon} data-icon='inline-start' />
          )}
          {t(agentQuotaModeLabel(mode))}
        </Button>
      </SheetFooter>
    </>
  )
}

export function AgentCustomerDrawer({
  customer,
  groupLimits,
  mode,
  onOpenChange,
  open,
}: AgentCustomerDrawerProps) {
  const { t } = useTranslation()
  const titles: Record<AgentCustomerDrawerMode, string> = {
    create: t('Create customer'),
    edit: t('Edit customer'),
    quota: t('Quota operation'),
  }
  const close = () => onOpenChange(false)

  return (
    <Sheet open={open} onOpenChange={onOpenChange}>
      <SheetContent className={sideDrawerContentClassName('sm:max-w-[600px]')}>
        <SheetHeader className={sideDrawerHeaderClassName()}>
          <SheetTitle>{titles[mode]}</SheetTitle>
          <SheetDescription>
            {customer?.username ?? t('Manage customers')}
          </SheetDescription>
        </SheetHeader>
        {mode === 'create' && (
          <CreateCustomerPanel groupLimits={groupLimits} onClose={close} />
        )}
        {mode === 'edit' && customer && (
          <EditCustomerPanel
            customer={customer}
            groupLimits={groupLimits}
            onClose={close}
          />
        )}
        {mode === 'quota' && customer && (
          <CustomerQuotaPanel customer={customer} onClose={close} />
        )}
      </SheetContent>
    </Sheet>
  )
}
