import { useState } from 'react'
import { useMutation } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { isCurrencyDisplayEnabled } from '@/lib/currency'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Field, FieldDescription, FieldLabel } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { saveBalanceThreshold, type BalanceRow } from './api'
import { formatThreshold, parseThreshold, thresholdInput } from './threshold'

export type ThresholdTarget = {
  row?: BalanceRow
  saved: number | null
  inherited: number
}

export function ThresholdDialog({
  target,
  unit,
  onClose,
  onSaved,
}: {
  target: ThresholdTarget
  unit: string
  onClose: () => void
  onSaved: () => Promise<void>
}) {
  const { t } = useTranslation()
  const { row, saved, inherited } = target
  const [value, setValue] = useState(() => thresholdInput(saved ?? inherited))
  const quota = parseThreshold(value)
  const invalid = quota === undefined
  const mutation = useMutation({
    mutationFn: (next: number | null) => saveBalanceThreshold(row, next),
    onSuccess: async (result) => {
      if (result.success) {
        toast.success(t('Saved successfully'))
        await onSaved()
      }
    },
    retry: false,
  })
  const busy = mutation.isPending
  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open && !busy) onClose()
      }}
    >
      <DialogContent showCloseButton={!busy} className='sm:max-w-md'>
        <DialogHeader>
          <DialogTitle>
            {row ? t('Set customer threshold') : t('Default threshold')}
          </DialogTitle>
          <DialogDescription>
            {row
              ? t('Only applies to {{name}} in your list.', {
                  name: row.username,
                })
              : t(
                  'Applies to your accounts without an individual threshold. Saved across sign-ins.'
                )}
          </DialogDescription>
        </DialogHeader>
        <form
          className='grid gap-4'
          onSubmit={(event) => {
            event.preventDefault()
            if (quota !== undefined && !busy) mutation.mutate(quota)
          }}
        >
          <Field data-invalid={invalid}>
            <FieldLabel htmlFor='sales-threshold'>
              {t('Low balance threshold')} ({unit})
            </FieldLabel>
            <Input
              id='sales-threshold'
              type='number'
              inputMode='decimal'
              min='0'
              step={isCurrencyDisplayEnabled() ? 'any' : 1}
              value={value}
              disabled={busy}
              required
              aria-invalid={invalid}
              onChange={(event) => {
                setValue(event.target.value)
                mutation.reset()
              }}
            />
            <FieldDescription>
              {row ? t('Default threshold') : t('Platform default')} ·{' '}
              {formatThreshold(inherited)}
            </FieldDescription>
            {invalid ? (
              <p className='text-destructive text-sm' role='alert'>
                {t('Please enter a valid number')}
              </p>
            ) : (
              <FieldDescription>
                {quota === 0
                  ? t(
                      'Zero disables low balance flags. Depleted balances are still shown.'
                    )
                  : `0 < ${t('Balance')} ≤ ${formatThreshold(quota)}`}
              </FieldDescription>
            )}
            {(mutation.isError || mutation.data?.success === false) && (
              <p role='alert' className='text-destructive text-sm'>
                {mutation.data?.message || t('Save failed')}
              </p>
            )}
          </Field>
          <DialogFooter>
            {saved != null && (
              <Button
                type='button'
                variant='ghost'
                className='sm:me-auto'
                disabled={busy}
                onClick={() => mutation.mutate(null)}
              >
                {row ? t('Use my default') : t('Use platform default')}
              </Button>
            )}
            <Button
              type='button'
              variant='outline'
              disabled={busy}
              onClick={onClose}
            >
              {t('Cancel')}
            </Button>
            <Button type='submit' disabled={busy || invalid}>
              {busy ? t('Saving...') : t('Save')}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
