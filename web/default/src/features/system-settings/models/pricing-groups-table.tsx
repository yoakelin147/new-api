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
import { useMemo, useState } from 'react'
import {
  ArrowDown,
  ArrowUp,
  Copy,
  GripVertical,
  MoreHorizontal,
  Pencil,
  Plus,
  Search,
  Trash2,
} from 'lucide-react'
import { flushSync } from 'react-dom'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { cn } from '@/lib/utils'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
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
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { ConfirmDialog } from '@/components/confirm-dialog'
import {
  applyGroupChanges,
  movePricingGroup,
  readPricingGroups,
  serializePricingGroups,
  type PricingGroup,
} from './group-pricing-data'
import { PricingGroupEditor } from './pricing-group-editor'

type Props = {
  groupRatio: string
  userUsableGroups: string
  savedGroupRatio?: string
  savedUserUsableGroups?: string
  disabled?: boolean
  onChange: (field: string, value: string) => void
}

export function PricingGroupsTable(props: Props) {
  const { t } = useTranslation()
  const [query, setQuery] = useState('')
  const [filter, setFilter] = useState('all')
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(10)
  const [selected, setSelected] = useState(new Set<string>())
  const [dragged, setDragged] = useState<string | null>(null)
  const [dropTarget, setDropTarget] = useState<string | null>(null)
  const [editing, setEditing] = useState<{
    mode: 'edit' | 'add' | 'batch'
    row: PricingGroup
  } | null>(null)
  const [deleting, setDeleting] = useState<string | null>(null)
  const data = useMemo(() => {
    try {
      return {
        rows: readPricingGroups(props.groupRatio, props.userUsableGroups),
        saved: readPricingGroups(
          props.savedGroupRatio ?? props.groupRatio,
          props.savedUserUsableGroups ?? props.userUsableGroups
        ),
        error: false,
      }
    } catch {
      return { rows: [], saved: [], error: true }
    }
  }, [
    props.groupRatio,
    props.userUsableGroups,
    props.savedGroupRatio,
    props.savedUserUsableGroups,
  ])
  const savedByName = new Map(data.saved.map((row) => [row.name, row]))
  const dirty = new Set(
    data.rows
      .filter(
        (row) =>
          JSON.stringify(row) !== JSON.stringify(savedByName.get(row.name))
      )
      .map((row) => row.name)
  )
  const selectedRows = data.rows.filter((row) => selected.has(row.name))
  const filtered = data.rows.filter(
    (row) =>
      (row.name + ' ' + row.description)
        .toLowerCase()
        .includes(query.toLowerCase()) &&
      (filter === 'all' ||
        (filter === 'selectable' && row.selectable) ||
        (filter === 'internal' && !row.selectable) ||
        (filter === 'dirty' && dirty.has(row.name)))
  )
  const pages = Math.max(1, Math.ceil(filtered.length / pageSize))
  const currentPage = Math.min(page, pages)
  const visible = filtered.slice(
    (currentPage - 1) * pageSize,
    currentPage * pageSize
  )
  const emit = (rows: PricingGroup[]) => {
    try {
      const values = serializePricingGroups(rows)
      props.onChange('GroupRatio', values.GroupRatio)
      props.onChange('UserUsableGroups', values.UserUsableGroups)
    } catch {
      toast.error(t('Invalid group configuration'))
    }
  }
  const move = (name: string, direction: number) => {
    const index = data.rows.findIndex((row) => row.name === name)
    const target = data.rows[index + direction]
    if (target) emit(movePricingGroup(data.rows, name, target.name))
  }
  const add = (row?: PricingGroup) =>
    setEditing({
      mode: 'add',
      row: row
        ? { ...row, name: row.name + '-copy' }
        : { name: '', ratio: '1', selectable: true, description: '' },
    })
  if (data.error)
    return (
      <p role='alert' className='text-destructive'>
        {t('Invalid group pricing JSON. Switch to JSON to correct it.')}
      </p>
    )
  return (
    <div className='flex flex-col gap-4'>
      <div className='flex flex-wrap items-center gap-2'>
        <div className='relative min-w-48 flex-1'>
          <Search className='text-muted-foreground pointer-events-none absolute top-2.5 left-3 size-4' />
          <Input
            aria-label={t('Search group name or description')}
            placeholder={t('Search group name or description')}
            className='pl-9'
            value={query}
            onChange={(event) => {
              setQuery(event.target.value)
              setPage(1)
            }}
          />
        </div>
        <Select
          items={[
            { value: 'all', label: t('All groups') },
            { value: 'selectable', label: t('User selectable') },
            { value: 'internal', label: t('Internal only') },
            { value: 'dirty', label: t('Unsaved changes') },
          ]}
          value={filter}
          onValueChange={(value) => {
            setFilter(value ?? 'all')
            setPage(1)
          }}
        >
          <SelectTrigger>
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectGroup>
              <SelectItem value='all'>{t('All groups')}</SelectItem>
              <SelectItem value='selectable'>{t('User selectable')}</SelectItem>
              <SelectItem value='internal'>{t('Internal only')}</SelectItem>
              <SelectItem value='dirty'>{t('Unsaved changes')}</SelectItem>
            </SelectGroup>
          </SelectContent>
        </Select>
        <Button onClick={() => add()} disabled={props.disabled}>
          <Plus data-icon='inline-start' />
          {t('Add group')}
        </Button>
      </div>
      <p className='text-muted-foreground text-xs'>
        {t(
          'Drag the handle to reorder groups. Save to retain the JSON order; routing priority is unchanged.'
        )}
      </p>
      {selectedRows.length > 0 && (
        <div className='bg-muted flex flex-wrap items-center gap-2 rounded-md p-3'>
          <span className='mr-auto text-sm'>
            {t('{{count}} groups selected', { count: selectedRows.length })}
          </span>
          <Button
            variant='outline'
            size='sm'
            disabled={props.disabled}
            onClick={() =>
              setEditing({
                mode: 'batch',
                row: {
                  name: '',
                  ratio: '',
                  selectable: false,
                  description: '',
                },
              })
            }
          >
            {t('Batch edit')}
          </Button>
          <Button
            variant='ghost'
            size='sm'
            onClick={() => setSelected(new Set())}
          >
            {t('Clear selection')}
          </Button>
        </div>
      )}
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead className='w-10' />
            <TableHead className='w-10'>
              <Checkbox
                aria-label={t('Select current page')}
                checked={
                  visible.length > 0 &&
                  visible.every((row) => selected.has(row.name))
                }
                onCheckedChange={(checked) =>
                  setSelected((current) => {
                    const next = new Set(current)
                    visible.forEach((row) => {
                      if (checked) next.add(row.name)
                      else next.delete(row.name)
                    })
                    return next
                  })
                }
              />
            </TableHead>
            <TableHead>{t('Group name')}</TableHead>
            <TableHead className='w-24'>{t('Ratio')}</TableHead>
            <TableHead className='hidden w-32 sm:table-cell'>
              {t('User selectable')}
            </TableHead>
            <TableHead className='hidden md:table-cell'>
              {t('Description')}
            </TableHead>
            <TableHead className='w-24 text-right'>{t('Actions')}</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {visible.map((row) => (
            <TableRow
              key={row.name}
              className={cn(
                dragged === row.name
                  ? 'bg-primary/15! ring-primary/50 ring-2 transition-none ring-inset'
                  : dropTarget === row.name &&
                      'bg-primary/5 ring-primary/30 ring-1 ring-inset'
              )}
              onDragOver={(event) => {
                if (dragged && !props.disabled) {
                  event.preventDefault()
                  setDropTarget(row.name)
                }
              }}
              onDrop={(event) => {
                event.preventDefault()
                if (dragged && !props.disabled)
                  emit(movePricingGroup(data.rows, dragged, row.name))
                setDragged(null)
                setDropTarget(null)
              }}
            >
              <TableCell>
                <Button
                  variant='ghost'
                  size='icon-sm'
                  draggable={!props.disabled}
                  disabled={props.disabled}
                  className='cursor-grab active:cursor-grabbing'
                  aria-label={t('Reorder {{group}}', { group: row.name })}
                  onDragStart={(event) => {
                    event.dataTransfer.setData('text/plain', row.name)
                    event.dataTransfer.effectAllowed = 'move'
                    // Apply the row color before the browser captures the drag preview.
                    flushSync(() => setDragged(row.name))
                    const element = event.currentTarget.closest('tr')
                    if (element) {
                      const rect = element.getBoundingClientRect()
                      event.dataTransfer.setDragImage(
                        element,
                        event.clientX - rect.left,
                        event.clientY - rect.top
                      )
                    }
                  }}
                  onDragEnd={() => {
                    setDragged(null)
                    setDropTarget(null)
                  }}
                  onKeyDown={(event) => {
                    if (event.key === 'ArrowUp' || event.key === 'ArrowDown') {
                      event.preventDefault()
                      move(row.name, event.key === 'ArrowUp' ? -1 : 1)
                    }
                  }}
                >
                  <GripVertical />
                </Button>
              </TableCell>
              <TableCell>
                <Checkbox
                  aria-label={t('Select {{group}}', { group: row.name })}
                  checked={selected.has(row.name)}
                  onCheckedChange={(checked) =>
                    setSelected((current) => {
                      const next = new Set(current)
                      if (checked) next.add(row.name)
                      else next.delete(row.name)
                      return next
                    })
                  }
                />
              </TableCell>
              <TableCell className='max-w-64'>
                <Button
                  variant='ghost'
                  size='sm'
                  className='max-w-full justify-start'
                  disabled={props.disabled}
                  onClick={() => setEditing({ mode: 'edit', row })}
                >
                  <span className='truncate'>{row.name}</span>
                </Button>
                {dirty.has(row.name) && (
                  <Badge variant='secondary'>{t('Unsaved changes')}</Badge>
                )}
              </TableCell>
              <TableCell className='font-mono tabular-nums'>
                {row.ratio}x
              </TableCell>
              <TableCell className='hidden sm:table-cell'>
                <Badge variant={row.selectable ? 'outline' : 'secondary'}>
                  {t(row.selectable ? 'User selectable' : 'Internal only')}
                </Badge>
              </TableCell>
              <TableCell className='hidden max-w-64 md:table-cell'>
                <span
                  className='text-muted-foreground block truncate'
                  title={row.description}
                >
                  {row.selectable ? row.description || '-' : '-'}
                </span>
              </TableCell>
              <TableCell>
                <div className='flex justify-end gap-1'>
                  <Button
                    variant='ghost'
                    size='icon-sm'
                    disabled={props.disabled}
                    aria-label={t('Edit {{group}}', { group: row.name })}
                    onClick={() => setEditing({ mode: 'edit', row })}
                  >
                    <Pencil />
                  </Button>
                  <DropdownMenu>
                    <DropdownMenuTrigger
                      render={
                        <Button
                          variant='ghost'
                          size='icon-sm'
                          disabled={props.disabled}
                          aria-label={t('More actions for {{group}}', {
                            group: row.name,
                          })}
                        />
                      }
                    >
                      <MoreHorizontal />
                    </DropdownMenuTrigger>
                    <DropdownMenuContent align='end'>
                      <DropdownMenuGroup>
                        <DropdownMenuItem onClick={() => add(row)}>
                          <Copy />
                          {t('Duplicate')}
                        </DropdownMenuItem>
                        <DropdownMenuItem
                          disabled={data.rows[0]?.name === row.name}
                          onClick={() => move(row.name, -1)}
                        >
                          <ArrowUp />
                          {t('Move up')}
                        </DropdownMenuItem>
                        <DropdownMenuItem
                          disabled={data.rows.at(-1)?.name === row.name}
                          onClick={() => move(row.name, 1)}
                        >
                          <ArrowDown />
                          {t('Move down')}
                        </DropdownMenuItem>
                        <DropdownMenuItem onClick={() => setDeleting(row.name)}>
                          <Trash2 />
                          {t('Delete')}
                        </DropdownMenuItem>
                      </DropdownMenuGroup>
                    </DropdownMenuContent>
                  </DropdownMenu>
                </div>
              </TableCell>
            </TableRow>
          ))}
          {visible.length === 0 && (
            <TableRow>
              <TableCell
                colSpan={7}
                className='text-muted-foreground h-24 text-center'
              >
                {t('No matching groups')}
              </TableCell>
            </TableRow>
          )}
        </TableBody>
      </Table>
      <div className='flex flex-wrap items-center justify-between gap-2 text-sm'>
        <span className='text-muted-foreground'>
          {t('{{count}} groups', { count: filtered.length })}
        </span>
        <div className='flex items-center gap-2'>
          <Select
            value={String(pageSize)}
            onValueChange={(value) => {
              setPageSize(Number(value))
              setPage(1)
            }}
          >
            <SelectTrigger aria-label={t('Rows per page')}>
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectGroup>
                {[10, 20, 50].map((size) => (
                  <SelectItem key={size} value={String(size)}>
                    {size}
                  </SelectItem>
                ))}
              </SelectGroup>
            </SelectContent>
          </Select>
          <Button
            variant='outline'
            size='sm'
            disabled={currentPage === 1}
            onClick={() => setPage(currentPage - 1)}
          >
            {t('Previous')}
          </Button>
          <span className='tabular-nums'>
            {currentPage} / {pages}
          </span>
          <Button
            variant='outline'
            size='sm'
            disabled={currentPage === pages}
            onClick={() => setPage(currentPage + 1)}
          >
            {t('Next')}
          </Button>
        </div>
      </div>
      {editing && (
        <PricingGroupEditor
          key={editing.mode + editing.row.name}
          mode={editing.mode}
          row={editing.row}
          rows={data.rows}
          count={selectedRows.length}
          disabled={props.disabled}
          onClose={() => setEditing(null)}
          onApply={(changes, name) => {
            if (editing.mode === 'batch')
              emit(
                applyGroupChanges(
                  data.rows,
                  new Set(selectedRows.map((row) => row.name)),
                  changes
                )
              )
            else if (editing.mode === 'add') {
              emit([...data.rows, { ...editing.row, ...changes, name: name! }])
              setQuery('')
              setFilter('all')
              setPage(Math.floor(data.rows.length / pageSize) + 1)
            } else
              emit(
                applyGroupChanges(
                  data.rows,
                  new Set([editing.row.name]),
                  changes
                )
              )
            setEditing(null)
          }}
        />
      )}
      <ConfirmDialog
        open={deleting !== null}
        onOpenChange={(open) => {
          if (!open) setDeleting(null)
        }}
        title={t('Delete group')}
        desc={t(
          'Remove this group from pricing and selectable groups? Changes apply after saving.'
        )}
        destructive
        handleConfirm={() => {
          emit(data.rows.filter((row) => row.name !== deleting))
          setDeleting(null)
        }}
      />
    </div>
  )
}
