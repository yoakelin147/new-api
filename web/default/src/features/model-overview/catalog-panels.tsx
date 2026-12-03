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
import { ArrowUpRight, Boxes, ChartNoAxesColumn, Layers } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { cn } from '@/lib/utils'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import type { GroupCatalog, ModelQuote, PriceChange } from './api'
import { BasePrice, ChangedPrice } from './price'

export function OverviewGroupSummary({ catalog }: { catalog: GroupCatalog }) {
  const { t, i18n } = useTranslation()
  const format = new Intl.NumberFormat(i18n.language)
  const ratio = new Intl.NumberFormat(i18n.language, {
    minimumFractionDigits: 2,
    maximumFractionDigits: 4,
  })
  const min = catalog.min_ratio
  const max = catalog.max_ratio
  const range =
    min == null || max == null
      ? '—'
      : min === max
        ? `${ratio.format(min)}×`
        : `${ratio.format(min)}×–${ratio.format(max)}×`
  const stats = [
    {
      icon: Layers,
      label: t('Quotable groups'),
      value: format.format(catalog.group_count),
      note: t('Customer-selectable groups'),
    },
    {
      icon: Boxes,
      label: t('Available Models'),
      value: format.format(catalog.model_count),
      note: t('Unique model names'),
    },
    {
      icon: ChartNoAxesColumn,
      label: t('Standard multiplier range'),
      value: range,
      note: t('Excludes customer-specific overrides'),
    },
  ]
  return (
    <div className='grid grid-cols-2 gap-2.5 sm:gap-3 lg:grid-cols-3'>
      {stats.map(({ icon: Icon, label, value, note }, index) => (
        <Card
          key={label}
          size='sm'
          className={cn(
            'gap-0 rounded-xl py-3 shadow-none ring-0 sm:py-4',
            index === 2
              ? 'col-span-2 border border-indigo-500/15 bg-indigo-500/8 lg:col-span-1'
              : 'border'
          )}
        >
          <CardContent className='space-y-1.5 px-3 sm:px-4'>
            <p className='flex items-center gap-2 text-xs font-medium sm:text-sm'>
              <Icon
                aria-hidden='true'
                className='size-4 shrink-0 text-indigo-600 dark:text-indigo-400'
              />
              {label}
            </p>
            <p className='text-xl font-semibold tracking-tight tabular-nums sm:text-2xl'>
              {value}
            </p>
            <p className='text-muted-foreground text-xs'>{note}</p>
          </CardContent>
        </Card>
      ))}
    </div>
  )
}

export function OverviewGroupTable({
  catalog,
  onChoose,
}: {
  catalog: GroupCatalog
  onChoose: (name: string) => void
}) {
  const { t, i18n } = useTranslation()
  const ratio = new Intl.NumberFormat(i18n.language, {
    minimumFractionDigits: 2,
    maximumFractionDigits: 4,
  })
  const scale = Math.max(1, catalog.max_ratio ?? 1)
  return (
    <Table>
      <TableHeader className='bg-muted/60'>
        <TableRow>
          <TableHead className='w-[33%] px-2.5 sm:px-4'>{t('Group')}</TableHead>
          <TableHead className='w-[32%]'>
            {t('Standard multiplier')}{' '}
            <span className='text-muted-foreground ml-1 hidden text-xs font-normal sm:inline'>
              {t('1× reference line')}
            </span>
          </TableHead>
          <TableHead>{t('Available Models')}</TableHead>
          <TableHead className='hidden px-4 text-right sm:table-cell'>
            {t('Operation')}
          </TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {catalog.page.items.map((group) => (
          <TableRow key={group.name} className='h-14'>
            <TableCell className='px-2.5 sm:px-4'>
              <div className='hidden font-semibold sm:block'>{group.name}</div>
              <Button
                variant='link'
                size='sm'
                className='h-auto justify-start px-0 text-left font-semibold text-indigo-700 sm:hidden dark:text-indigo-300'
                disabled={group.model_count === 0}
                onClick={() => onChoose(group.name)}
                aria-label={t('View model prices for {{group}}', {
                  group: group.name,
                })}
              >
                {group.name}
                <ArrowUpRight aria-hidden='true' data-icon='inline-end' />
              </Button>
              {group.description && (
                <div className='text-muted-foreground max-w-64 text-xs whitespace-normal'>
                  {group.description}
                </div>
              )}
            </TableCell>
            <TableCell>
              <div className='flex min-w-24 items-center gap-2 sm:min-w-36 sm:gap-3'>
                <span className='font-semibold tabular-nums sm:min-w-12'>
                  {ratio.format(group.ratio)}×
                </span>
                <span
                  className='relative h-1.5 w-10 rounded-full bg-indigo-500/14 sm:w-28'
                  aria-hidden='true'
                >
                  <span
                    className='block h-full rounded-full bg-indigo-500 dark:bg-indigo-400'
                    style={{ width: `${(group.ratio / scale) * 100}%` }}
                  />
                  <span
                    className='bg-foreground/55 absolute -inset-y-0.5 w-px -translate-x-1/2'
                    style={{ left: `${(1 / scale) * 100}%` }}
                  />
                </span>
              </div>
            </TableCell>
            <TableCell className='text-muted-foreground tabular-nums'>
              {group.model_count.toLocaleString(i18n.language)}
            </TableCell>
            <TableCell className='hidden px-4 text-right sm:table-cell'>
              <Button
                variant='ghost'
                size='sm'
                className='text-indigo-700 dark:text-indigo-300'
                disabled={group.model_count === 0}
                onClick={() => onChoose(group.name)}
                aria-label={t('View model prices for {{group}}', {
                  group: group.name,
                })}
              >
                {t('View model prices')}{' '}
                <ArrowUpRight aria-hidden='true' data-icon='inline-end' />
              </Button>
            </TableCell>
          </TableRow>
        ))}
      </TableBody>
    </Table>
  )
}

export function OverviewPriceTable({
  rows,
  selectedGroup,
  onDetails,
}: {
  rows: ModelQuote[]
  selectedGroup: string
  onDetails: (quote: ModelQuote) => void
}) {
  const { t } = useTranslation()
  return (
    <Table>
      <TableHeader className='bg-muted/60'>
        <TableRow>
          <TableHead className='w-[30%] px-4'>{t('Model')}</TableHead>
          <TableHead>{t('Platform base price · 1×')}</TableHead>
          <TableHead>{t('Groups')}</TableHead>
          <TableHead className='px-4 text-right'>{t('Details')}</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {rows.map((model) => {
          const groups = model.enable_groups
          const shown =
            selectedGroup && groups.includes(selectedGroup)
              ? [
                  selectedGroup,
                  ...groups.filter((group) => group !== selectedGroup),
                ].slice(0, 2)
              : groups.slice(0, 2)
          return (
            <TableRow key={model.model_name} className='h-14'>
              <TableCell className='px-4 font-semibold'>
                {model.model_name}
              </TableCell>
              <TableCell>
                <BasePrice name={model.model_name} price={model} compact />
              </TableCell>
              <TableCell>
                <div className='flex max-w-64 flex-wrap gap-1'>
                  {shown.map((group) => (
                    <Badge
                      key={group}
                      variant='outline'
                      className='max-w-full truncate'
                    >
                      {group}
                    </Badge>
                  ))}
                  {groups.length > shown.length && (
                    <Badge variant='secondary'>
                      {t('+{{count}} more', {
                        count: groups.length - shown.length,
                      })}
                    </Badge>
                  )}
                </div>
              </TableCell>
              <TableCell className='px-4 text-right'>
                <Button
                  size='sm'
                  variant='ghost'
                  onClick={() => onDetails(model)}
                  aria-label={`${t('Details')}: ${model.model_name}`}
                >
                  {t('Details')}
                  <ArrowUpRight aria-hidden='true' data-icon='inline-end' />
                </Button>
              </TableCell>
            </TableRow>
          )
        })}
      </TableBody>
    </Table>
  )
}

export function OverviewChangesTable({
  rows,
  seen,
  onDetails,
}: {
  rows: PriceChange[]
  seen: number
  onDetails: (change: PriceChange) => void
}) {
  const { t, i18n } = useTranslation()
  const date = new Intl.DateTimeFormat(i18n.language, {
    dateStyle: 'short',
    timeStyle: 'short',
  })
  return (
    <Table>
      <TableHeader className='bg-muted/60'>
        <TableRow>
          <TableHead className='px-4'>{t('Time')}</TableHead>
          <TableHead>{t('Name')}</TableHead>
          <TableHead>{t('Before')}</TableHead>
          <TableHead>{t('After')}</TableHead>
          <TableHead className='px-4 text-right'>{t('Details')}</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {rows.map((change) => (
          <TableRow key={change.id} className='h-14'>
            <TableCell className='text-muted-foreground px-4 tabular-nums'>
              {date.format(change.created_at * 1000)}
            </TableCell>
            <TableCell className='font-medium'>
              {change.name}{' '}
              {change.id > seen && (
                <Badge variant='secondary'>{t('Unread')}</Badge>
              )}
            </TableCell>
            <TableCell>
              <ChangedPrice name={change.name} value={change.before} compact />
            </TableCell>
            <TableCell>
              <ChangedPrice name={change.name} value={change.after} compact />
            </TableCell>
            <TableCell className='px-4 text-right'>
              <Button
                size='sm'
                variant='ghost'
                onClick={() => onDetails(change)}
                aria-label={`${t('Details')}: ${change.name}`}
              >
                {t('Details')}
              </Button>
            </TableCell>
          </TableRow>
        ))}
      </TableBody>
    </Table>
  )
}
