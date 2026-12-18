import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Label } from '@/components/ui/label'
import { RadioGroup, RadioGroupItem } from '@/components/ui/radio-group'
import { ConfirmDialog } from '@/components/confirm-dialog'
import { formatRatio } from './ratio-rules'
import type { RatioAction, RatioChange } from './types'

export function RatioConfirmation({
  action,
  busy,
  onCancel,
  onConfirm,
}: {
  action: RatioAction
  busy: boolean
  onCancel: () => void
  onConfirm: (request: RatioChange) => void
}) {
  const { t } = useTranslation()
  const { source } = action
  const merging = action.kind === 'merge'
  const target = merging ? action.target : undefined
  const [keep, setKeep] = useState<'legacy' | 'current' | null>(null)
  const title = merging ? t('Merge rule') : t('Delete rule')
  return (
    <ConfirmDialog
      open
      onOpenChange={(open) => {
        if (!open && !busy) onCancel()
      }}
      title={title}
      confirmText={merging ? t('Confirm merge') : t('Confirm delete')}
      destructive={!merging}
      isLoading={busy}
      disabled={!!target && !keep}
      className='max-h-[calc(100dvh-2rem)] overflow-y-auto'
      handleConfirm={() => {
        if (action.kind === 'delete') onConfirm(action)
        else if (!target || keep)
          onConfirm({ ...action, keep: keep ?? 'legacy' })
      }}
      desc={
        <div className='grid gap-2'>
          <p className='text-foreground font-medium break-all'>
            #{source.channel_id} {source.channel_name} ·{' '}
            {source.model_name || t('Channel default')}
          </p>
          {source.group && (
            <p className='break-all'>
              {t('Legacy rule')} · {source.group}
            </p>
          )}
          {!target && (
            <p className='break-all'>
              {formatRatio(source.upstream_ratio)} ·{' '}
              {source.enabled ? t('Enabled') : t('Disabled')} {source.remark}
            </p>
          )}
          {merging && (
            <p>
              {target
                ? t(
                    'Choose which ratio, status and remark to keep. The legacy rule will be removed.'
                  )
                : t(
                    'This rule will apply to all groups for the same channel and model scope. Its status will be preserved.'
                  )}
            </p>
          )}
          <p className='text-foreground'>
            {t(
              'This can change historical profit reports and re-exports. Customer charges are unchanged.'
            )}
          </p>
        </div>
      }
    >
      {target && (
        <RadioGroup
          aria-label={t('Rule')}
          value={keep}
          onValueChange={(value) => {
            if (value === 'current' || value === 'legacy') setKeep(value)
          }}
        >
          {(['current', 'legacy'] as const).map((key) => {
            const row = key === 'current' ? target : source
            return (
              <Label
                key={key}
                htmlFor={'keep-ratio-' + key}
                className='has-data-checked:border-primary flex cursor-pointer items-start gap-3 rounded-lg border p-3'
              >
                <RadioGroupItem value={key} id={'keep-ratio-' + key} />
                <span className='grid min-w-0 gap-1.5 leading-snug'>
                  <span>
                    {key === 'current' ? t('Existing rule') : t('Legacy rule')}{' '}
                    · {formatRatio(row.upstream_ratio)}
                  </span>
                  <span className='text-muted-foreground text-xs break-all'>
                    {row.enabled ? t('Enabled') : t('Disabled')} {row.remark}
                  </span>
                </span>
              </Label>
            )
          })}
        </RadioGroup>
      )}
    </ConfirmDialog>
  )
}
