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
import { Badge } from '@/components/ui/badge'
import {
  Combobox,
  ComboboxInput,
  ComboboxContent,
  ComboboxList,
  ComboboxItem,
  ComboboxEmpty,
} from '@/components/ui/combobox'
import { groupChoiceNames, type PricingGroup } from './group-pricing-data'

export function GroupChoice(props: {
  id: string
  value: string
  onChange: (value: string) => void
  groups: PricingGroup[]
  legacyNames: string[]
  compactHint?: boolean
}) {
  const { t } = useTranslation()
  const pricing = new Map(props.groups.map((group) => [group.name, group]))
  const names = groupChoiceNames(
    [...pricing.keys()],
    props.legacyNames,
    props.value
  )
  const unregistered = props.value.trim() !== '' && !pricing.has(props.value)
  const query = props.value.trim().toLowerCase()
  return (
    <div className='flex flex-col gap-2'>
      <Combobox
        items={names}
        // Keep candidates current when reopening interrupts the close animation.
        filteredItems={names.filter((name) =>
          name.toLowerCase().includes(query)
        )}
        value={props.value || null}
        inputValue={props.value}
        onValueChange={(value) => {
          if (value !== null) props.onChange(value)
        }}
        onInputValueChange={(value, details) => {
          if (
            details.reason === 'input-change' ||
            details.reason === 'input-clear'
          )
            props.onChange(value)
        }}
      >
        <ComboboxInput
          id={props.id}
          className='w-full'
          placeholder={t('Search or enter a group name')}
        />
        <ComboboxContent>
          <ComboboxEmpty>{t('Search or enter a group name')}</ComboboxEmpty>
          <ComboboxList>
            {(name: string) => {
              const group = pricing.get(name)
              return (
                <ComboboxItem key={name} value={name}>
                  <span className='flex min-w-0 flex-1 flex-col gap-0.5'>
                    <span className='truncate'>{name}</span>
                    {group && (
                      <span className='text-muted-foreground truncate text-xs'>
                        {group.ratio}x
                        {group.description ? ` · ${group.description}` : ''}
                      </span>
                    )}
                  </span>
                  {!group && (
                    <Badge variant='secondary'>
                      {t('Not in pricing groups')}
                    </Badge>
                  )}
                </ComboboxItem>
              )
            }}
          </ComboboxList>
        </ComboboxContent>
      </Combobox>
      {unregistered && (
        <p className='text-muted-foreground text-xs'>
          {props.compactHint
            ? t('Not in pricing groups')
            : t(
                'This name is not in pricing groups. Selecting it here does not create a pricing group or grant access.'
              )}
        </p>
      )}
    </div>
  )
}
