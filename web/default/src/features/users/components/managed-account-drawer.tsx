import { useId, useState } from 'react'
import { z } from 'zod'
import { useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetFooter,
  SheetHeader,
  SheetTitle,
} from '@/components/ui/sheet'
import { Textarea } from '@/components/ui/textarea'
import { ConfirmDialog } from '@/components/confirm-dialog'
import {
  sideDrawerContentClassName,
  sideDrawerFooterClassName,
  sideDrawerFormClassName,
  sideDrawerHeaderClassName,
} from '@/components/drawer-layout'
import { PasswordInput } from '@/components/password-input'
import { request, showAgentActionError } from '@/features/agents/api'

type Account = {
  id: string | number
  username: string
  display_name: string
  agent_remark?: string
}

export function ManagedAccountDrawer(props: {
  account: Account
  mode: 'admin' | 'agent'
  onSaved?: () => void
  onClose: () => void
}) {
  const { t } = useTranslation()
  const id = useId()
  const [open, setOpen] = useState(true)
  const [confirming, setConfirming] = useState(false)
  const customer = props.mode === 'agent'
  const account = props.account
  const schema = z.object({
    display_name: z
      .string()
      .trim()
      .refine(
        (name) =>
          !customer || (name.length > 0 && Array.from(name).length <= 20),
        t('Enter a display name of 1 to 20 characters.')
      ),
    agent_remark: z.string().max(255),
    password: z.string().refine((password) => {
      if (customer && !password) return true
      const length = Array.from(password).length
      return (
        length >= 8 &&
        length <= 20 &&
        password.trim().length > 0 &&
        new TextEncoder().encode(password).length <= 72
      )
    }, t('Use 8 to 20 characters, not just spaces, and at most 72 bytes.')),
  })
  const {
    register,
    handleSubmit,
    reset,
    formState: { errors, isSubmitting, isDirty },
  } = useForm<z.infer<typeof schema>>({
    resolver: zodResolver(schema),
    defaultValues: {
      display_name: account.display_name || account.username,
      agent_remark: account.agent_remark ?? '',
      password: '',
    },
  })

  const submit = handleSubmit(async (values) => {
    if (values.password && !confirming) {
      setConfirming(true)
      return
    }
    const credential = values.password
      ? { password: values.password, confirmed: true }
      : {}
    try {
      if (customer) {
        await request('patch', `/api/agents/customers/${account.id}/account`, {
          ...(values.display_name !==
            (account.display_name || account.username) && {
            display_name: values.display_name,
          }),
          ...(values.agent_remark !== (account.agent_remark ?? '') && {
            agent_remark: values.agent_remark,
          }),
          ...credential,
        })
      } else {
        await request(
          'post',
          `/api/user/${account.id}/reset_password`,
          credential
        )
      }
      toast.success(
        values.password
          ? t('Password reset successfully')
          : t('Saved successfully')
      )
      reset()
      setOpen(false)
      props.onSaved?.()
    } catch (error) {
      showAgentActionError(
        error instanceof Error ? error : new Error(t('Request failed'))
      )
    } finally {
      setConfirming(false)
    }
  })

  return (
    <Sheet
      open={open}
      onOpenChange={(next) => {
        if (!isSubmitting && !confirming) setOpen(next)
      }}
      onOpenChangeComplete={(next) => {
        if (!next) props.onClose()
      }}
    >
      <SheetContent className={sideDrawerContentClassName('sm:max-w-md')}>
        <SheetHeader className={sideDrawerHeaderClassName('pe-12 sm:pe-12')}>
          <SheetTitle>
            {customer ? t('Edit customer account') : t('Reset password')}
          </SheetTitle>
          <SheetDescription className='break-all'>
            {account.username}
            {!customer && ` · #${account.id}`}
          </SheetDescription>
        </SheetHeader>
        <form
          id={id}
          autoComplete='off'
          className={sideDrawerFormClassName('gap-4')}
          onSubmit={submit}
        >
          {customer && (
            <div className='grid gap-2'>
              <Label htmlFor={`${id}-display`}>{t('Display name')}</Label>
              <Input
                id={`${id}-display`}
                {...register('display_name')}
                disabled={isSubmitting}
                aria-invalid={!!errors.display_name}
              />
              {errors.display_name && (
                <p role='alert' className='text-destructive text-sm'>
                  {errors.display_name.message}
                </p>
              )}
            </div>
          )}
          <div className='grid gap-2'>
            <Label htmlFor={`${id}-password`}>
              {customer ? t('Reset password') : t('New password')}
            </Label>
            <PasswordInput
              id={`${id}-password`}
              autoComplete='new-password'
              {...register('password')}
              disabled={isSubmitting}
              aria-invalid={!!errors.password}
              placeholder={
                customer
                  ? t('Leave blank to keep the current password')
                  : t('New password')
              }
            />
            {errors.password && (
              <p role='alert' className='text-destructive text-sm'>
                {errors.password.message}
              </p>
            )}
          </div>
          {customer && (
            <div className='grid gap-2'>
              <Label htmlFor={`${id}-remark`}>{t('Remark')}</Label>
              <Textarea
                id={`${id}-remark`}
                {...register('agent_remark')}
                rows={4}
                maxLength={255}
                disabled={isSubmitting}
              />
            </div>
          )}
        </form>
        <SheetFooter className={sideDrawerFooterClassName()}>
          <Button
            type='button'
            variant='outline'
            disabled={isSubmitting}
            onClick={() => setOpen(false)}
          >
            {t('Cancel')}
          </Button>
          <Button
            type='submit'
            form={id}
            disabled={!isDirty || isSubmitting || confirming}
          >
            {customer ? t('Save') : t('Reset password')}
          </Button>
        </SheetFooter>
        <ConfirmDialog
          open={confirming}
          onOpenChange={(next) => {
            if (!isSubmitting) setConfirming(next)
          }}
          title={t('Confirm password reset')}
          desc={
            customer
              ? t(
                  'Reset the password for {{name}}? The old password will stop working.',
                  { name: account.username }
                )
              : t(
                  'Reset the password for {{name}} (#{{id}})? The old password will stop working.',
                  { name: account.username, id: account.id }
                )
          }
          confirmText={t('Reset password')}
          destructive
          isLoading={isSubmitting}
          handleConfirm={() => {
            void submit()
          }}
        />
      </SheetContent>
    </Sheet>
  )
}
