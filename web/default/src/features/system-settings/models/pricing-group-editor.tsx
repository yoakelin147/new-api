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
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Button } from '@/components/ui/button'
import {
  Field,
  FieldDescription,
  FieldGroup,
  FieldLabel,
} from '@/components/ui/field'
import { Input } from '@/components/ui/input'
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
  SheetContent,
  SheetFooter,
  SheetHeader,
  SheetTitle,
  SheetDescription,
} from '@/components/ui/sheet'
import { Switch } from '@/components/ui/switch'
import { Textarea } from '@/components/ui/textarea'
import { ConfirmDialog } from '@/components/confirm-dialog'
import {
  sideDrawerContentClassName,
  sideDrawerFormClassName,
  sideDrawerHeaderClassName,
  sideDrawerFooterClassName,
} from '@/components/drawer-layout'
import type { PricingGroup } from './group-pricing-data'

export function PricingGroupEditor(props: {
  mode: 'edit' | 'add' | 'batch'
  row: PricingGroup
  rows: PricingGroup[]
  count: number
  disabled?: boolean
  onClose: () => void
  onApply: (changes: Partial<Omit<PricingGroup, 'name'>>, name?: string) => void
}) {
  const { t } = useTranslation()
  const [draft, setDraft] = useState(props.row)
  const [visibility, setVisibility] = useState('keep')
  const [error, setError] = useState('')
  const [discard, setDiscard] = useState(false)
  const batch = props.mode === 'batch'
  const dirty =
    JSON.stringify(draft) !== JSON.stringify(props.row) || visibility !== 'keep'
  const close = () => (dirty ? setDiscard(true) : props.onClose())
  const apply = () => {
    if (!batch && !draft.name.trim()) {
      setError(t('Group name is required'))
      return
    }
    if (
      props.mode === 'add' &&
      props.rows.some((row) => row.name === draft.name.trim())
    ) {
      setError(t('Group name already exists'))
      return
    }
    if (
      (!batch || draft.ratio !== '') &&
      (!draft.ratio.trim() ||
        !Number.isFinite(Number(draft.ratio)) ||
        Number(draft.ratio) < 0)
    ) {
      setError(t('Ratio must be a non-negative number'))
      return
    }
    if (batch) {
      const changes: Partial<PricingGroup> = {}
      if (draft.ratio !== '') changes.ratio = draft.ratio
      if (visibility !== 'keep') changes.selectable = visibility === 'yes'
      if (Object.keys(changes).length === 0) {
        setError(t('Choose at least one field to change'))
        return
      }
      props.onApply(changes)
    } else
      props.onApply(
        {
          ratio: draft.ratio,
          selectable: draft.selectable,
          description: draft.description,
        },
        draft.name.trim()
      )
  }
  return (
    <>
      <Sheet
        open
        onOpenChange={(open) => {
          if (!open) close()
        }}
      >
        <SheetContent className={sideDrawerContentClassName('sm:max-w-md')}>
          <SheetHeader className={sideDrawerHeaderClassName()}>
            <SheetTitle>
              {t(
                batch
                  ? 'Batch edit'
                  : props.mode === 'add'
                    ? 'Add group'
                    : 'Edit group'
              )}
            </SheetTitle>
            <SheetDescription>
              {batch
                ? t('{{count}} groups selected', { count: props.count })
                : props.mode === 'edit'
                  ? props.row.name
                  : t('Configure the new group before applying changes.')}
            </SheetDescription>
          </SheetHeader>
          <div className={sideDrawerFormClassName()}>
            <FieldGroup>
              {!batch && (
                <Field>
                  <FieldLabel htmlFor='pricing-group-name'>
                    {t('Group name')}
                  </FieldLabel>
                  <Input
                    id='pricing-group-name'
                    value={draft.name}
                    readOnly={props.mode === 'edit'}
                    disabled={props.disabled}
                    onChange={(event) =>
                      setDraft({ ...draft, name: event.target.value })
                    }
                  />
                  <FieldDescription>
                    {t(
                      'Existing group identifiers are fixed. Duplicate a group to create a similar one.'
                    )}
                  </FieldDescription>
                </Field>
              )}
              <Field>
                <FieldLabel htmlFor='pricing-group-ratio'>
                  {t('Ratio')}
                </FieldLabel>
                <Input
                  id='pricing-group-ratio'
                  type='number'
                  min={0}
                  step='any'
                  value={draft.ratio}
                  disabled={props.disabled}
                  placeholder={batch ? t('Keep existing ratios') : '1'}
                  onChange={(event) =>
                    setDraft({ ...draft, ratio: event.target.value })
                  }
                />
              </Field>
              <Field>
                <FieldLabel htmlFor='pricing-group-selectable'>
                  {t('User selectable')}
                </FieldLabel>
                {batch ? (
                  <Select
                    items={[
                      { value: 'keep', label: t('Keep existing visibility') },
                      { value: 'yes', label: t('Allow user selection') },
                      { value: 'no', label: t('Internal only') },
                    ]}
                    value={visibility}
                    onValueChange={(value) => setVisibility(value ?? 'keep')}
                    disabled={props.disabled}
                  >
                    <SelectTrigger id='pricing-group-selectable'>
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                      <SelectGroup>
                        <SelectItem value='keep'>
                          {t('Keep existing visibility')}
                        </SelectItem>
                        <SelectItem value='yes'>
                          {t('Allow user selection')}
                        </SelectItem>
                        <SelectItem value='no'>{t('Internal only')}</SelectItem>
                      </SelectGroup>
                    </SelectContent>
                  </Select>
                ) : (
                  <Switch
                    id='pricing-group-selectable'
                    checked={draft.selectable}
                    disabled={props.disabled}
                    onCheckedChange={(checked) =>
                      setDraft({ ...draft, selectable: checked })
                    }
                  />
                )}
              </Field>
              {!batch && (
                <Field>
                  <FieldLabel htmlFor='pricing-group-description'>
                    {t('Description')}
                  </FieldLabel>
                  <Textarea
                    id='pricing-group-description'
                    rows={4}
                    value={draft.description}
                    disabled={props.disabled || !draft.selectable}
                    onChange={(event) =>
                      setDraft({ ...draft, description: event.target.value })
                    }
                  />
                </Field>
              )}
              {error && (
                <p role='alert' className='text-destructive text-sm'>
                  {error}
                </p>
              )}
              <FieldDescription>
                {t(
                  'Apply changes to the draft, then save group ratios on the page.'
                )}
              </FieldDescription>
            </FieldGroup>
          </div>
          <SheetFooter className={sideDrawerFooterClassName()}>
            <Button variant='outline' disabled={props.disabled} onClick={close}>
              {t('Cancel')}
            </Button>
            <Button disabled={props.disabled} onClick={apply}>
              {t('Apply changes')}
            </Button>
          </SheetFooter>
        </SheetContent>
      </Sheet>
      <ConfirmDialog
        open={discard}
        onOpenChange={setDiscard}
        title={t('Discard unapplied changes?')}
        desc={t(
          'The current editor has unapplied changes. Discard them and close?'
        )}
        handleConfirm={props.onClose}
      />
    </>
  )
}
