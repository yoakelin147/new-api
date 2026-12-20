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
import { useTranslation } from 'react-i18next'
import { Button } from '@/components/ui/button'
import { Field, FieldGroup, FieldLabel } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import {
  generateVideoExpr,
  type VideoVisualConfig,
} from '@/features/pricing/lib/video-expr'
import { PriceInput } from './model-pricing-inputs'
import { usePricingCurrency } from './pricing-currency'

export function VideoExpressionEditor({
  config,
  onChange,
}: {
  config: VideoVisualConfig
  onChange: (config: VideoVisualConfig) => void
}) {
  const { t } = useTranslation()
  const { cnyRate } = usePricingCurrency()
  const update = (patch: Partial<VideoVisualConfig>) =>
    onChange({ ...config, ...patch })
  const noVideoName = config.no_video_name ?? t('Without reference video')
  const hasVideoName = config.has_video_name ?? t('With reference video')
  const changeSpecName = (
    field: 'no_video_name' | 'has_video_name',
    value: string
  ) =>
    update({
      no_video_name: noVideoName,
      has_video_name: hasVideoName,
      [field]: value,
    })
  return (
    <div className='flex flex-col gap-4'>
      <p className='text-muted-foreground text-sm'>
        {t('Video Token Pricing')} · {cnyRate ? 'CNY' : 'USD'} / 1M tokens
      </p>
      <p className='text-muted-foreground text-xs'>
        {t(
          'Video prices, request fields and reservation are all saved in this model expression. Actual task usage is supplied as c.'
        )}
      </p>
      {!generateVideoExpr(config) && (
        <p role='alert' className='text-destructive text-sm'>
          {t(
            'Enter complete video prices, distinct specification names and a matching default resolution before saving.'
          )}
        </p>
      )}
      <FieldGroup className='grid gap-3 sm:grid-cols-2'>
        <Field>
          <FieldLabel htmlFor='expr-no-video-name'>
            {t('Specification name without reference video')}
          </FieldLabel>
          <Input
            id='expr-no-video-name'
            value={noVideoName}
            maxLength={80}
            onChange={(event) =>
              changeSpecName('no_video_name', event.target.value)
            }
          />
        </Field>
        <Field>
          <FieldLabel htmlFor='expr-has-video-name'>
            {t('Specification name with reference video')}
          </FieldLabel>
          <Input
            id='expr-has-video-name'
            value={hasVideoName}
            maxLength={80}
            onChange={(event) =>
              changeSpecName('has_video_name', event.target.value)
            }
          />
        </Field>
      </FieldGroup>
      <p className='text-muted-foreground text-xs'>
        {t(
          'Specification names appear in the model marketplace and billing tiers; reference-video conditions remain the same.'
        )}
      </p>
      <FieldGroup className='grid gap-3 sm:grid-cols-2'>
        <Field>
          <FieldLabel htmlFor='expr-video-usage'>
            {t('Billed token field')}
          </FieldLabel>
          <Input
            id='expr-video-usage'
            placeholder='auto'
            value={config.usage_field}
            onChange={(event) => update({ usage_field: event.target.value })}
          />
        </Field>
        <Field>
          <FieldLabel htmlFor='expr-video-resolution'>
            {t('Default resolution')}
          </FieldLabel>
          <Input
            id='expr-video-resolution'
            value={config.default_resolution}
            onChange={(event) =>
              update({ default_resolution: event.target.value })
            }
          />
        </Field>
      </FieldGroup>
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>{t('Resolution')}</TableHead>
            <TableHead>{noVideoName}</TableHead>
            <TableHead>{hasVideoName}</TableHead>
            <TableHead>{t('Actions')}</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {config.prices.map((row, index) => (
            <TableRow key={index}>
              <TableCell>
                <Input
                  aria-label={`${t('Resolution')} ${index + 1}`}
                  value={row.resolution}
                  onChange={(event) =>
                    update({
                      prices: config.prices.map((item, i) =>
                        i === index
                          ? { ...item, resolution: event.target.value }
                          : item
                      ),
                    })
                  }
                />
              </TableCell>
              {(['no_video', 'has_video'] as const).map((field) => {
                const label = `${t(field === 'no_video' ? 'Without reference video' : 'With reference video')} ${index + 1}`
                const setPrice = (value: string) =>
                  update({
                    prices: config.prices.map((item, i) =>
                      i === index ? { ...item, [field]: value } : item
                    ),
                  })
                return (
                  <TableCell key={field}>
                    <PriceInput
                      compact
                      label={label}
                      value={row[field]}
                      onChange={setPrice}
                    />
                  </TableCell>
                )
              })}
              <TableCell>
                <Button
                  type='button'
                  variant='ghost'
                  size='sm'
                  onClick={() =>
                    update({
                      prices: config.prices.filter((_, i) => i !== index),
                    })
                  }
                >
                  {t('Delete')}
                </Button>
              </TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
      <Button
        type='button'
        variant='outline'
        size='sm'
        className='self-start'
        onClick={() =>
          update({
            prices: [
              ...config.prices,
              { resolution: '', no_video: '', has_video: '' },
            ],
          })
        }
      >
        {t('Add resolution')}
      </Button>
      <details className='rounded-lg border p-3'>
        <summary className='cursor-pointer text-sm font-medium'>
          {t('Upstream field mapping and reservation')}
        </summary>
        <FieldGroup className='mt-3 grid gap-3 sm:grid-cols-2'>
          {(
            [
              {
                field: 'request_resolution_field',
                label: 'Request resolution field',
              },
              {
                field: 'response_resolution_field',
                label: 'Response resolution field',
              },
              {
                field: 'reference_video_field',
                label: 'Reference video field',
              },
            ] as const
          ).map(({ field, label }) => (
            <Field key={field}>
              <FieldLabel htmlFor={`expr-${field}`}>{t(label)}</FieldLabel>
              <Input
                id={`expr-${field}`}
                value={config[field]}
                onChange={(event) => update({ [field]: event.target.value })}
              />
            </Field>
          ))}
          <Field>
            <FieldLabel htmlFor='expr-video-reserved'>
              {t('Reserved video tokens')}
            </FieldLabel>
            <Input
              id='expr-video-reserved'
              type='number'
              min='0'
              max='2147483647'
              step='1'
              value={config.reserved_tokens}
              onChange={(event) =>
                update({ reserved_tokens: event.target.value })
              }
            />
          </Field>
        </FieldGroup>
        <p className='text-muted-foreground mt-3 text-xs'>
          {t(
            '0 estimates tokens from dimensions × seconds × 24 / 1024. For other suppliers or custom resolutions, set a reserved token count; final billing always uses upstream usage. No media is downloaded.'
          )}
        </p>
      </details>
    </div>
  )
}
