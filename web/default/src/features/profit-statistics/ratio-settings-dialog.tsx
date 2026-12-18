import { useMemo, useRef, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Save } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { cn } from '@/lib/utils'
import { useMediaQuery } from '@/hooks/use-media-query'
import { Button } from '@/components/ui/button'
import { ComboboxInput } from '@/components/ui/combobox-input'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Field, FieldGroup, FieldLabel } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { RatioInput } from '@/components/ratio-input'
import type { Channel } from '@/features/channels/types'
import {
  changeRatioRule,
  getChannelProfitRatios,
  saveChannelProfitRatio,
} from './api'
import { RatioConfirmation } from './ratio-confirmation'
import { findRatioTarget } from './ratio-rules'
import { RatioRulesTable } from './ratio-rules-table'
import type {
  ChannelProfitRatio,
  ChannelProfitRatioInput,
  RatioAction,
} from './types'

type RatioForm = Omit<ChannelProfitRatioInput, 'upstream_ratio'> & {
  upstream_ratio: string
}
const EMPTY_RATIO_FORM: RatioForm = {
  channel_id: 0,
  model_name: '',
  upstream_ratio: '0',
  enabled: true,
  remark: '',
}

export function RatioSettingsDialog(props: {
  owner: string
  channels: Channel[]
  channelOptions: { value: string; label: string }[]
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const searchRef = useRef<HTMLInputElement>(null)
  const wide = useMediaQuery('(min-width: 64rem)')
  const [showEditor, setShowEditor] = useState(false)
  const [form, setForm] = useState<RatioForm>(EMPTY_RATIO_FORM)
  const { data, isLoading, isError, refetch } = useQuery({
    queryKey: ['channel-profit-ratios', props.owner],
    queryFn: getChannelProfitRatios,
    enabled: props.open,
  })
  const { channels } = props
  const selectedChannel = channels.find(
    (channel) => channel.id === form.channel_id
  )
  const modelOptions = useMemo(() => {
    if (!props.open) return []
    const models = new Set<string>()
    const sourceChannels = selectedChannel ? [selectedChannel] : channels
    for (const channel of sourceChannels) {
      for (const model of channel.models.split(',')) {
        const trimmed = model.trim()
        if (trimmed) models.add(trimmed)
      }
    }
    return [...models].sort().map((model) => ({
      value: model,
      label: model,
    }))
  }, [channels, selectedChannel, props.open])
  const resetForm = () => {
    setForm(EMPTY_RATIO_FORM)
    setShowEditor(false)
  }
  const [action, setAction] = useState<RatioAction | null>(null)
  const refresh = () =>
    Promise.all([
      queryClient.invalidateQueries({
        queryKey: ['channel-profit-ratios', props.owner],
      }),
      queryClient.invalidateQueries({
        queryKey: ['profit-statistics', props.owner],
      }),
    ])
  const saveMutation = useMutation({
    mutationFn: saveChannelProfitRatio,
    onSuccess: (result) => {
      if (!result.success) {
        toast.error(result.message || t('Save failed'))
        return
      }
      toast.success(t('Saved successfully'))
      resetForm()
      return refresh()
    },
  })
  const changeMutation = useMutation({
    mutationFn: changeRatioRule,
    onSuccess: (result, request) => {
      setAction(null)
      if (!result.success) {
        toast.error(result.message || t('Request failed'))
      } else {
        toast.success(
          request.kind === 'delete'
            ? t('Deleted successfully')
            : t('Saved successfully')
        )
        if (
          form.id &&
          (request.source.id === form.id ||
            (request.kind === 'merge' && request.target?.id === form.id))
        )
          resetForm()
      }
      return refresh()
    },
  })
  const busy = saveMutation.isPending || changeMutation.isPending

  const submit = () => {
    if (!Number.isSafeInteger(form.channel_id) || form.channel_id <= 0) {
      toast.error(t('Channel ID is required'))
      return
    }
    const ratio = Number(form.upstream_ratio)
    if (!form.upstream_ratio.trim() || !Number.isFinite(ratio) || ratio < 0) {
      toast.error(t('Upstream ratio must be non-negative'))
      return
    }
    saveMutation.mutate({
      ...form,
      model_name: form.model_name?.trim(),
      upstream_ratio: ratio,
    })
  }

  const editRatio = (row: ChannelProfitRatio) => {
    setShowEditor(true)
    setForm({
      id: row.id,
      channel_id: row.channel_id,
      model_name: row.model_name || '',
      upstream_ratio: String(row.upstream_ratio),
      enabled: row.enabled,
      remark: row.remark || '',
    })
  }

  return (
    <Dialog
      open={props.open}
      onOpenChange={(open) => {
        if (!open) {
          setAction(null)
          resetForm()
        }
        props.onOpenChange(open)
      }}
    >
      <DialogContent
        className='flex h-[min(44rem,calc(100dvh-2rem))] w-[calc(100vw-2rem)] flex-col overflow-hidden sm:max-w-6xl'
        initialFocus={wide ? searchRef : false}
      >
        <DialogHeader className='shrink-0'>
          <DialogTitle>{t('Upstream Ratio Settings')}</DialogTitle>
          <DialogDescription>
            {t(
              'Leave the model blank for the channel default. A model-specific ratio takes priority.'
            )}
          </DialogDescription>
        </DialogHeader>

        <div className='grid min-h-0 flex-1 grid-cols-1 grid-rows-1 gap-5 lg:grid-cols-[17rem_minmax(0,1fr)]'>
          <FieldGroup
            className={cn(
              'min-h-0 min-w-0 gap-4 overflow-y-auto px-1 pb-1 lg:border-e lg:pe-5',
              !showEditor && 'hidden lg:flex'
            )}
          >
            <h3 className='font-semibold'>
              {form.id ? t('Edit Rule') : t('Add Rule')}
            </h3>
            <Field>
              <FieldLabel htmlFor='profit-rule-channel'>
                {t('Channel ID')}
              </FieldLabel>
              <ComboboxInput
                id='profit-rule-channel'
                options={props.channelOptions}
                value={form.channel_id ? String(form.channel_id) : ''}
                placeholder={t('Select or enter channel ID')}
                emptyText='No channels found'
                allowCustomValue
                onValueChange={(value) =>
                  setForm((current) => ({
                    ...current,
                    channel_id: Number(value) || 0,
                  }))
                }
              />
            </Field>
            <Field>
              <FieldLabel htmlFor='profit-rule-model'>{t('Model')}</FieldLabel>
              <ComboboxInput
                id='profit-rule-model'
                options={modelOptions}
                value={form.model_name || ''}
                placeholder={t('Channel default')}
                emptyText='No model found.'
                allowCustomValue
                onValueChange={(value) =>
                  setForm((current) => ({
                    ...current,
                    model_name: value,
                  }))
                }
              />
            </Field>
            <Field>
              <FieldLabel htmlFor='upstream-ratio'>
                {t('Upstream Ratio')}
              </FieldLabel>
              <RatioInput
                id='upstream-ratio'
                label={t('Upstream Ratio')}
                value={form.upstream_ratio}
                onValueChange={(value) =>
                  setForm((current) => ({
                    ...current,
                    upstream_ratio: value,
                  }))
                }
              />
            </Field>
            <Field>
              <FieldLabel htmlFor='profit-rule-remark'>
                {t('Remark')}
              </FieldLabel>
              <Input
                id='profit-rule-remark'
                value={form.remark || ''}
                onChange={(event) =>
                  setForm((current) => ({
                    ...current,
                    remark: event.target.value,
                  }))
                }
              />
            </Field>
            <Button type='button' onClick={submit} disabled={busy}>
              <Save data-icon='inline-start' />
              {form.id ? t('Update') : t('Save')}
            </Button>
            <Button
              type='button'
              variant='outline'
              className={form.id ? undefined : 'lg:hidden'}
              onClick={resetForm}
            >
              {form.id ? t('Cancel Edit') : t('Back')}
            </Button>
          </FieldGroup>
          <div
            className={cn('min-h-0 min-w-0', showEditor && 'hidden lg:block')}
          >
            <RatioRulesTable
              rows={data?.data ?? []}
              loading={isLoading}
              failed={isError || data?.success === false}
              busy={busy}
              editingId={form.id}
              searchRef={searchRef}
              onRetry={() => void refetch()}
              onAdd={() => setShowEditor(true)}
              onEdit={editRatio}
              onDelete={(source) => setAction({ kind: 'delete', source })}
              onMerge={(source) =>
                setAction({
                  kind: 'merge',
                  source,
                  target: findRatioTarget(data?.data ?? [], source),
                })
              }
            />
          </div>
        </div>
        {action && (
          <RatioConfirmation
            action={action}
            busy={changeMutation.isPending}
            onCancel={() => setAction(null)}
            onConfirm={(request) => changeMutation.mutate(request)}
          />
        )}
      </DialogContent>
    </Dialog>
  )
}
