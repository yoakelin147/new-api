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
import { useEffect, useState } from 'react'
import { useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { Pencil } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { useAuthStore } from '@/stores/auth-store'
import { getCurrencyDisplay, getCurrencyLabel } from '@/lib/currency'
import { formatQuota, parseQuotaFromDollars } from '@/lib/format'
import { Button } from '@/components/ui/button'
import {
  Form,
  FormControl,
  FormDescription,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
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
import { Textarea } from '@/components/ui/textarea'
import {
  SideDrawerSection,
  sideDrawerContentClassName,
  sideDrawerFooterClassName,
  sideDrawerFormClassName,
  sideDrawerHeaderClassName,
} from '@/components/drawer-layout'
import { MultiSelect } from '@/components/multi-select'
import { getSalesUsers } from '@/features/system-settings/permissions/sales/api'
import type { SalesUser } from '@/features/system-settings/permissions/sales/types'
import { createUser, updateUser, getUser, getGroups } from '../api'
import {
  BINDING_FIELDS,
  ERROR_MESSAGES,
  SUCCESS_MESSAGES,
  USER_ROLE,
} from '../constants'
import {
  userFormSchema,
  type UserFormValues,
  USER_FORM_DEFAULT_VALUES,
  transformFormDataToPayload,
  transformUserToFormDefaults,
} from '../lib'
import { type User } from '../types'
import { UserQuotaDialog } from './user-quota-dialog'
import { useUsers } from './users-provider'

type UsersMutateDrawerProps = {
  open: boolean
  onOpenChange: (open: boolean) => void
  currentRow?: User
}

export function UsersMutateDrawer({
  open,
  onOpenChange,
  currentRow,
}: UsersMutateDrawerProps) {
  const { t } = useTranslation()
  const isUpdate = !!currentRow
  const operatorRole = useAuthStore((state) => state.auth.user?.role)
  const { triggerRefresh } = useUsers()
  const queryClient = useQueryClient()
  const [isSubmitting, setIsSubmitting] = useState(false)
  const [quotaDialogOpen, setQuotaDialogOpen] = useState(false)

  // Fetch groups
  const { data: groupsData } = useQuery({
    queryKey: ['groups'],
    queryFn: getGroups,
    staleTime: 5 * 60 * 1000,
  })

  const groups = groupsData?.data || []

  const form = useForm<UserFormValues>({
    resolver: zodResolver(userFormSchema),
    defaultValues: USER_FORM_DEFAULT_VALUES,
  })

  const role = form.watch('role')
  const isAgent = role === USER_ROLE.AGENT
  const canAssignSales = role === USER_ROLE.USER || isAgent
  const userQuery = useQuery({
    queryKey: ['user', currentRow?.id],
    queryFn: async () => {
      const result = await getUser(currentRow!.id)
      if (!result.success || !result.data) {
        throw new Error(result.message || 'Failed to load user')
      }
      return result.data
    },
    enabled: open && isUpdate,
    refetchOnWindowFocus: false,
    refetchOnReconnect: false,
  })
  const salesQuery = useQuery({
    queryKey: ['sales-users', 'user-form-options'],
    queryFn: async () => {
      const sales: SalesUser[] = []
      for (let page = 1; ; page++) {
        const result = await getSalesUsers('', page, 100)
        if (!result.success || !result.data) {
          throw new Error(result.message || 'Failed to load sales users')
        }
        sales.push(...(result.data.items ?? []))
        if (sales.length >= result.data.total || !result.data.items?.length) {
          return sales
        }
      }
    },
    enabled: open && canAssignSales,
  })
  const salesOptions = (salesQuery.data ?? []).map((sales) => ({
    value: String(sales.id),
    label: `${sales.username}${sales.display_name && sales.display_name !== sales.username ? ` · ${sales.display_name}` : ''} (#${sales.id})${sales.status === 2 ? ` · ${t('Disabled')}` : ''}`,
  }))
  const isResellerCustomer = isUpdate && !!userQuery.data?.agent_id
  const inheritedSales = userQuery.data?.inherited_sales_user_ids ?? []
  const userNotReady =
    isUpdate && (!userQuery.data || userQuery.isFetching || userQuery.isError)

  // Load existing data when updating
  useEffect(() => {
    if (open && isUpdate && userQuery.data) {
      form.reset(transformUserToFormDefaults(userQuery.data))
    } else if (open && !isUpdate) {
      // For create, reset to defaults
      form.reset(USER_FORM_DEFAULT_VALUES)
    }
  }, [open, isUpdate, userQuery.data, form])

  const { meta: currencyMeta } = getCurrencyDisplay()
  const currencyLabel = getCurrencyLabel()
  const tokensOnly = currencyMeta.kind === 'tokens'

  const currentQuotaRaw = form.watch('quota_dollars') || 0
  const roleOptions = [
    { value: String(USER_ROLE.USER), label: t('Common User') },
    { value: String(USER_ROLE.SALES), label: t('Sales') },
    ...(!currentRow
      ? [{ value: String(USER_ROLE.AGENT), label: t('Reseller') }]
      : []),
    ...(operatorRole === USER_ROLE.ROOT
      ? [{ value: String(USER_ROLE.ADMIN), label: t('Admin') }]
      : []),
  ]
  const canEditRole =
    !isUpdate ||
    currentRow?.role === USER_ROLE.USER ||
    currentRow?.role === USER_ROLE.SALES

  const onSubmit = async (data: UserFormValues) => {
    if (
      userNotReady ||
      (canAssignSales && (salesQuery.isPending || salesQuery.isError))
    )
      return
    if (!isUpdate) {
      const passwordLength = data.password?.length || 0
      if (passwordLength < 8 || passwordLength > 20) {
        form.setError('password', {
          type: 'manual',
          message: t('Password must be between 8 and 20 characters'),
        })
        return
      }
    }

    setIsSubmitting(true)
    try {
      const payload = transformFormDataToPayload(data, currentRow?.id)
      const result = isUpdate
        ? await updateUser(payload as typeof payload & { id: number })
        : await createUser(payload)

      if (result.success) {
        toast.success(
          isUpdate
            ? t(SUCCESS_MESSAGES.USER_UPDATED)
            : t(SUCCESS_MESSAGES.USER_CREATED)
        )
        onOpenChange(false)
        triggerRefresh()
        for (const key of [
          'sales-users',
          'sales-customers',
          'available-sales-customers',
        ]) {
          void queryClient.invalidateQueries({ queryKey: [key] })
        }
      } else {
        toast.error(
          result.message ||
            (isUpdate
              ? t(ERROR_MESSAGES.UPDATE_FAILED)
              : t(ERROR_MESSAGES.CREATE_FAILED))
        )
      }
    } catch (_error) {
      toast.error(t(ERROR_MESSAGES.UNEXPECTED))
    } finally {
      setIsSubmitting(false)
    }
  }

  const refreshUserData = async () => {
    if (!currentRow) return
    await userQuery.refetch()
    triggerRefresh()
  }

  return (
    <>
      <Sheet
        open={open}
        onOpenChange={onOpenChange}
        onOpenChangeComplete={(isOpen) => {
          if (!isOpen) form.reset()
        }}
      >
        <SheetContent
          className={sideDrawerContentClassName('sm:max-w-[600px]')}
        >
          <SheetHeader className={sideDrawerHeaderClassName()}>
            <SheetTitle>
              {isUpdate ? t('Update') : t('Create')} {t('User')}
            </SheetTitle>
            <SheetDescription>
              {isUpdate
                ? t('Update the user by providing necessary info.')
                : t('Add a new user by providing necessary info.')}
            </SheetDescription>
          </SheetHeader>
          <Form {...form}>
            <form
              id='user-form'
              onSubmit={form.handleSubmit(onSubmit)}
              className={sideDrawerFormClassName()}
            >
              {userQuery.isError && (
                <div role='alert' className='text-destructive text-sm'>
                  {t('Failed to load user')}
                  <Button
                    type='button'
                    variant='link'
                    onClick={() => void userQuery.refetch()}
                  >
                    {t('Retry')}
                  </Button>
                </div>
              )}
              {/* Basic Information */}
              <SideDrawerSection>
                <h3 className='text-sm font-medium'>
                  {t('Basic Information')}
                </h3>

                <FormField
                  control={form.control}
                  name='username'
                  render={({ field }) => (
                    <FormItem>
                      <FormLabel>{t('Username')}</FormLabel>
                      <FormControl>
                        <Input
                          {...field}
                          placeholder={t('Enter username')}
                          disabled={isUpdate}
                        />
                      </FormControl>
                      <FormMessage />
                    </FormItem>
                  )}
                />

                {canEditRole && (
                  <FormField
                    control={form.control}
                    name='role'
                    render={({ field }) => (
                      <FormItem>
                        <FormLabel>{t('Role')}</FormLabel>
                        <Select
                          items={roleOptions}
                          onValueChange={(value) =>
                            value !== null && field.onChange(parseInt(value))
                          }
                          value={String(field.value)}
                        >
                          <FormControl>
                            <SelectTrigger>
                              <SelectValue placeholder={t('Select a role')} />
                            </SelectTrigger>
                          </FormControl>
                          <SelectContent alignItemWithTrigger={false}>
                            <SelectGroup>
                              {roleOptions.map((option) => (
                                <SelectItem
                                  key={option.value}
                                  value={option.value}
                                >
                                  {option.label}
                                </SelectItem>
                              ))}
                            </SelectGroup>
                          </SelectContent>
                        </Select>
                        <FormDescription>
                          {t("Set the user's role (cannot be Root)")}
                        </FormDescription>
                        <FormMessage />
                      </FormItem>
                    )}
                  />
                )}

                {canAssignSales && (
                  <FormField
                    control={form.control}
                    name='sales_user_ids'
                    render={({ field }) => (
                      <FormItem>
                        {isResellerCustomer && (
                          <div className='grid gap-1 text-sm'>
                            <span className='font-medium'>
                              {t('Sales inherited from reseller')}
                            </span>
                            <span className='text-muted-foreground wrap-break-word'>
                              {inheritedSales
                                .map(
                                  (id) =>
                                    salesOptions.find(
                                      (option) => option.value === String(id)
                                    )?.label ?? `#${id}`
                                )
                                .join(', ') || '—'}
                            </span>
                          </div>
                        )}
                        <FormLabel>
                          {isResellerCustomer
                            ? t('Additional sales users')
                            : t('Assigned sales users')}{' '}
                          ({t('Optional')})
                        </FormLabel>
                        <FormControl>
                          <MultiSelect
                            options={salesOptions.filter(
                              (option) =>
                                !inheritedSales.includes(
                                  Number(option.value)
                                ) ||
                                (field.value ?? []).includes(
                                  Number(option.value)
                                )
                            )}
                            selected={(field.value ?? []).map(String)}
                            onChange={(values) =>
                              field.onChange(values.map(Number))
                            }
                            placeholder={
                              salesQuery.isPending
                                ? t('Loading...')
                                : t('Search and select sales users')
                            }
                            emptyText={t('No matching sales users')}
                            disabled={
                              isSubmitting ||
                              userNotReady ||
                              salesQuery.isPending ||
                              salesQuery.isError
                            }
                            maxVisibleChips={4}
                          />
                        </FormControl>
                        {!isResellerCustomer && (
                          <FormDescription>
                            {isAgent
                              ? t(
                                  'Sales can view this reseller’s own usage logs and the logs and bills of their customers.'
                                )
                              : t(
                                  'Select multiple sales users. Each can view this customer’s usage logs and cost statistics. Leave empty for no assignment.'
                                )}
                          </FormDescription>
                        )}
                        {salesQuery.isError && (
                          <div
                            role='alert'
                            className='text-destructive text-sm'
                          >
                            {t('Failed to load sales users')}
                            <Button
                              type='button'
                              variant='link'
                              onClick={() => void salesQuery.refetch()}
                            >
                              {t('Retry')}
                            </Button>
                          </div>
                        )}
                        <FormMessage />
                      </FormItem>
                    )}
                  />
                )}

                <FormField
                  control={form.control}
                  name='display_name'
                  render={({ field }) => (
                    <FormItem>
                      <FormLabel>{t('Display Name')}</FormLabel>
                      <FormControl>
                        <Input
                          {...field}
                          placeholder={t('Enter display name')}
                        />
                      </FormControl>
                      <FormDescription>
                        {t('Leave empty to use username')}
                      </FormDescription>
                      <FormMessage />
                    </FormItem>
                  )}
                />

                {!isUpdate && (
                  <FormField
                    control={form.control}
                    name='email'
                    render={({ field }) => (
                      <FormItem>
                        <FormLabel>
                          {t('Email')} ({t('Optional')})
                        </FormLabel>
                        <FormControl>
                          <Input
                            {...field}
                            type='email'
                            autoComplete='email'
                            placeholder={t('Email')}
                          />
                        </FormControl>
                        <FormMessage />
                      </FormItem>
                    )}
                  />
                )}

                {!isUpdate && (
                  <FormField
                    control={form.control}
                    name='password'
                    render={({ field }) => (
                      <FormItem>
                        <FormLabel>{t('Password')}</FormLabel>
                        <FormControl>
                          <Input
                            {...field}
                            type='password'
                            autoComplete='new-password'
                            placeholder={t('Enter password (min 8 characters)')}
                          />
                        </FormControl>
                        <FormMessage />
                      </FormItem>
                    )}
                  />
                )}
              </SideDrawerSection>

              {(isUpdate || isAgent) && (
                <SideDrawerSection>
                  {isUpdate && (
                    <h3 className='text-sm font-medium'>
                      {t('Group & Quota')}
                    </h3>
                  )}

                  <FormField
                    control={form.control}
                    name='group'
                    render={({ field }) => (
                      <FormItem>
                        <FormLabel>
                          {t(isAgent ? 'Default group' : 'Group')}
                        </FormLabel>
                        <Select
                          items={[
                            ...groups
                              .filter((group) => !isAgent || group !== 'auto')
                              .map((group) => ({
                                value: group,
                                label: group,
                              })),
                          ]}
                          onValueChange={field.onChange}
                          value={field.value}
                        >
                          <FormControl>
                            <SelectTrigger>
                              <SelectValue placeholder={t('Select a group')} />
                            </SelectTrigger>
                          </FormControl>
                          <SelectContent alignItemWithTrigger={false}>
                            <SelectGroup>
                              {groups
                                .filter((group) => !isAgent || group !== 'auto')
                                .map((group) => (
                                  <SelectItem key={group} value={group}>
                                    {group}
                                  </SelectItem>
                                ))}
                            </SelectGroup>
                          </SelectContent>
                        </Select>
                        <FormMessage />
                      </FormItem>
                    )}
                  />

                  {isUpdate && (
                    <FormField
                      control={form.control}
                      name='quota_dollars'
                      render={({ field }) => (
                        <FormItem>
                          <FormLabel>
                            {t('Remaining Quota ({{currency}})', {
                              currency: currencyLabel,
                            })}
                          </FormLabel>
                          <div className='flex gap-2'>
                            <FormControl>
                              <Input
                                value={
                                  tokensOnly
                                    ? String(field.value || 0)
                                    : (field.value || 0).toFixed(6)
                                }
                                readOnly
                                className='flex-1'
                              />
                            </FormControl>
                            <Button
                              type='button'
                              variant='outline'
                              onClick={() => setQuotaDialogOpen(true)}
                            >
                              <Pencil className='mr-1 h-4 w-4' />
                              {t('Adjust Quota')}
                            </Button>
                          </div>
                          <FormDescription>
                            {formatQuota(
                              parseQuotaFromDollars(field.value || 0)
                            )}
                          </FormDescription>
                          <FormMessage />
                        </FormItem>
                      )}
                    />
                  )}

                  <FormField
                    control={form.control}
                    name='remark'
                    render={({ field }) => (
                      <FormItem>
                        <FormLabel>{t('Remark')}</FormLabel>
                        <FormControl>
                          <Textarea
                            {...field}
                            placeholder={t(
                              'Admin notes (only visible to admins)'
                            )}
                            rows={3}
                          />
                        </FormControl>
                        <FormMessage />
                      </FormItem>
                    )}
                  />
                </SideDrawerSection>
              )}

              {/* Binding Information (Read-only) */}
              {isUpdate && (
                <SideDrawerSection>
                  <h3 className='text-sm font-medium'>
                    {t('Binding Information')}
                  </h3>
                  <p className='text-muted-foreground text-xs'>
                    {t(
                      'Third-party account bindings (read-only, managed by user in profile settings)'
                    )}
                  </p>

                  <div className='flex flex-col gap-3'>
                    {BINDING_FIELDS.map(({ key, label }) => (
                      <div key={key}>
                        <Label className='text-muted-foreground text-xs'>
                          {t(label)}
                        </Label>
                        <Input
                          value={
                            (currentRow?.[key as keyof User] as string) || '-'
                          }
                          disabled
                          className='mt-1'
                        />
                      </div>
                    ))}
                  </div>
                </SideDrawerSection>
              )}
            </form>
          </Form>
          <SheetFooter className={sideDrawerFooterClassName()}>
            <SheetClose render={<Button variant='outline' />}>
              {t('Close')}
            </SheetClose>
            <Button
              form='user-form'
              type='submit'
              disabled={
                isSubmitting ||
                userNotReady ||
                (canAssignSales && (salesQuery.isPending || salesQuery.isError))
              }
            >
              {isSubmitting ? t('Saving...') : t('Save changes')}
            </Button>
          </SheetFooter>
        </SheetContent>
      </Sheet>

      {/* Adjust Quota Dialog */}
      {currentRow && (
        <UserQuotaDialog
          open={quotaDialogOpen}
          onOpenChange={setQuotaDialogOpen}
          userId={currentRow.id}
          currentQuota={parseQuotaFromDollars(currentQuotaRaw || 0)}
          onSuccess={refreshUserData}
        />
      )}
    </>
  )
}
