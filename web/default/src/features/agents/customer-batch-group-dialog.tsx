import { useState } from 'react'
import { useTranslation } from 'react-i18next'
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
import { GroupPicker } from './group-picker'

export function CustomerBatchGroupDialog(props: {
  count: number
  groups: { key: string; name: string }[]
  pending: boolean
  canConfirm: boolean
  onClose: () => void
  onConfirm: (group: string) => void
}) {
  const { t } = useTranslation()
  const [target, setTarget] = useState<string | null>(null)
  return (
    <AlertDialog
      open
      onOpenChange={(open) => {
        if (!open && !props.pending) props.onClose()
      }}
    >
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>{t('Batch change user group')}</AlertDialogTitle>
          <AlertDialogDescription>
            {t(
              'Move {{count}} selected customers to the chosen group. Balances and personal rates stay unchanged; inherited rates may change.'
            )}
          </AlertDialogDescription>
        </AlertDialogHeader>
        <GroupPicker
          value={target}
          label={t('Target user group')}
          options={props.groups}
          disabled={props.pending}
          onChange={setTarget}
        />
        <AlertDialogFooter>
          <AlertDialogCancel disabled={props.pending}>
            {t('Cancel')}
          </AlertDialogCancel>
          <AlertDialogAction
            disabled={
              target === null ||
              !props.groups.some(({ key }) => key === target) ||
              props.pending ||
              !props.canConfirm
            }
            onClick={() => {
              if (target !== null) props.onConfirm(target)
            }}
          >
            {t('Confirm')}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  )
}
