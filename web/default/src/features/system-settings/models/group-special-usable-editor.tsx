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
import { useCallback, useMemo, useState } from 'react'
import { ChevronDown, ChevronUp, Plus, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Button } from '@/components/ui/button'
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import {
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
} from '@/components/ui/collapsible'
import { Input } from '@/components/ui/input'
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { StatusBadge } from '@/components/status-badge'
import { GroupChoice } from './group-choice'
import type { PricingGroup } from './group-pricing-data'

const OP_ADD = 'add' as const
const OP_REMOVE = 'remove' as const
const OP_APPEND = 'append' as const
const sectionCardClassName =
  'relative shadow-sm ring-0 before:pointer-events-none before:absolute before:inset-0 before:rounded-xl before:border before:border-border/90'
const sectionHeaderClassName = 'border-b bg-muted/20'

type OpType = typeof OP_ADD | typeof OP_REMOVE | typeof OP_APPEND

type Rule = {
  _id: string
  userGroup: string
  op: OpType
  targetGroup: string
  description: string
}

let _idCounter = 0
function uid() {
  return `gsu_${++_idCounter}`
}

function parsePrefix(rawKey: string): { op: OpType; groupName: string } {
  if (rawKey.startsWith('+:')) return { op: OP_ADD, groupName: rawKey.slice(2) }
  if (rawKey.startsWith('-:'))
    return { op: OP_REMOVE, groupName: rawKey.slice(2) }
  return { op: OP_APPEND, groupName: rawKey }
}

function toRawKey(op: OpType, groupName: string): string {
  if (op === OP_ADD) return `+:${groupName}`
  if (op === OP_REMOVE) return `-:${groupName}`
  return groupName
}

function safeParseJson(str: string): Record<string, Record<string, string>> {
  if (!str || !str.trim()) return {}
  try {
    return JSON.parse(str) as Record<string, Record<string, string>>
  } catch {
    return {}
  }
}

function flattenRules(nested: Record<string, Record<string, string>>): Rule[] {
  const rules: Rule[] = []
  for (const [userGroup, inner] of Object.entries(nested)) {
    if (typeof inner !== 'object' || inner === null) continue
    for (const [rawKey, desc] of Object.entries(inner)) {
      const { op, groupName } = parsePrefix(rawKey)
      rules.push({
        _id: uid(),
        userGroup,
        op,
        targetGroup: groupName,
        description:
          op === OP_REMOVE ? 'remove' : typeof desc === 'string' ? desc : '',
      })
    }
  }
  return rules
}

function nestRules(rules: Rule[]): Record<string, Record<string, string>> {
  const result: Record<string, Record<string, string>> = Object.create(null)
  for (const { userGroup, op, targetGroup, description } of rules) {
    if (!userGroup || !targetGroup) continue
    if (!result[userGroup]) result[userGroup] = Object.create(null)
    result[userGroup][toRawKey(op, targetGroup)] = description
  }
  return result
}

function serializeRules(rules: Rule[]): string {
  const nested = nestRules(rules)
  return Object.keys(nested).length === 0
    ? '{}'
    : JSON.stringify(nested, null, 2)
}

const OP_BADGE_MAP: Record<OpType, { variant: 'info' | 'danger' | 'neutral' }> =
  {
    [OP_ADD]: { variant: 'info' },
    [OP_REMOVE]: { variant: 'danger' },
    [OP_APPEND]: { variant: 'neutral' },
  }

type GroupSpecialUsableRulesEditorProps = {
  value: string
  onChange: (value: string) => void
  pricingGroups: PricingGroup[]
}

type GroupSectionProps = {
  groupName: string
  items: Rule[]
  pricingGroups: PricingGroup[]
  targetNames: string[]
  open: boolean
  onOpenChange: (open: boolean) => void
  onUpdate: (id: string, field: keyof Rule, val: string) => void
  onRemove: (id: string) => void
  onAdd: (groupName: string) => void
  onRemoveGroup: (groupName: string) => void
}

function GroupSection(props: GroupSectionProps) {
  const { t } = useTranslation()
  const { open, onOpenChange } = props
  const opLabels = {
    [OP_ADD]: t('Add (+:)'),
    [OP_REMOVE]: t('Remove (-:)'),
    [OP_APPEND]: t('Append'),
  }

  return (
    <Collapsible open={open} onOpenChange={onOpenChange}>
      <div className='rounded-lg border'>
        <div className='flex items-center justify-between p-3'>
          <div className='flex items-center gap-2'>
            <CollapsibleTrigger
              render={
                <Button variant='ghost' size='sm' className='h-6 w-6 p-0' />
              }
            >
              {open ? (
                <ChevronUp className='h-4 w-4' />
              ) : (
                <ChevronDown className='h-4 w-4' />
              )}
            </CollapsibleTrigger>
            <span className='font-semibold'>{props.groupName}</span>
            <StatusBadge variant='neutral' copyable={false}>
              {props.items.length} {t('rules')}
            </StatusBadge>
          </div>
          <div className='flex items-center gap-1'>
            <Button
              variant='ghost'
              size='sm'
              className='h-7 w-7 p-0'
              onClick={() => props.onAdd(props.groupName)}
            >
              <Plus className='h-4 w-4' />
            </Button>
            <Button
              variant='ghost'
              size='sm'
              className='text-destructive h-7 w-7 p-0'
              onClick={() => props.onRemoveGroup(props.groupName)}
            >
              <Trash2 className='h-4 w-4' />
            </Button>
          </div>
        </div>
        <CollapsibleContent>
          <div className='space-y-2 border-t p-3'>
            {props.items.map((rule) => (
              <div key={rule._id} className='flex flex-wrap items-start gap-2'>
                <Select
                  items={[
                    {
                      value: OP_ADD,
                      label: (
                        <StatusBadge
                          label={opLabels[OP_ADD]}
                          variant={OP_BADGE_MAP[OP_ADD].variant}
                          copyable={false}
                        />
                      ),
                    },
                    {
                      value: OP_REMOVE,
                      label: (
                        <StatusBadge
                          label={opLabels[OP_REMOVE]}
                          variant={OP_BADGE_MAP[OP_REMOVE].variant}
                          copyable={false}
                        />
                      ),
                    },
                    {
                      value: OP_APPEND,
                      label: (
                        <StatusBadge
                          label={opLabels[OP_APPEND]}
                          variant={OP_BADGE_MAP[OP_APPEND].variant}
                          copyable={false}
                        />
                      ),
                    },
                  ]}
                  value={rule.op}
                  onValueChange={(v) =>
                    v !== null && props.onUpdate(rule._id, 'op', v)
                  }
                >
                  <SelectTrigger className='w-[130px]'>
                    <SelectValue>
                      <StatusBadge
                        label={opLabels[rule.op]}
                        variant={OP_BADGE_MAP[rule.op].variant}
                        copyable={false}
                      />
                    </SelectValue>
                  </SelectTrigger>
                  <SelectContent alignItemWithTrigger={false}>
                    <SelectGroup>
                      <SelectItem value={OP_ADD}>
                        <StatusBadge
                          label={opLabels[OP_ADD]}
                          variant={OP_BADGE_MAP[OP_ADD].variant}
                          copyable={false}
                        />
                      </SelectItem>
                      <SelectItem value={OP_REMOVE}>
                        <StatusBadge
                          label={opLabels[OP_REMOVE]}
                          variant={OP_BADGE_MAP[OP_REMOVE].variant}
                          copyable={false}
                        />
                      </SelectItem>
                      <SelectItem value={OP_APPEND}>
                        <StatusBadge
                          label={opLabels[OP_APPEND]}
                          variant={OP_BADGE_MAP[OP_APPEND].variant}
                          copyable={false}
                        />
                      </SelectItem>
                    </SelectGroup>
                  </SelectContent>
                </Select>
                <div className='min-w-40 flex-1'>
                  <GroupChoice
                    id={`special-target-${rule._id}`}
                    value={rule.targetGroup}
                    onChange={(value) =>
                      props.onUpdate(rule._id, 'targetGroup', value)
                    }
                    groups={props.pricingGroups}
                    legacyNames={props.targetNames}
                    compactHint
                  />
                </div>
                {rule.op !== OP_REMOVE ? (
                  <Input
                    className='flex-1'
                    value={rule.description}
                    placeholder={t('Description')}
                    onChange={(e) =>
                      props.onUpdate(rule._id, 'description', e.target.value)
                    }
                  />
                ) : (
                  <div className='text-muted-foreground flex-1 px-3 text-sm'>
                    -
                  </div>
                )}
                <Button
                  variant='ghost'
                  size='sm'
                  className='text-destructive h-8 w-8 p-0'
                  onClick={() => props.onRemove(rule._id)}
                >
                  <Trash2 className='h-4 w-4' />
                </Button>
              </div>
            ))}
          </div>
        </CollapsibleContent>
      </div>
    </Collapsible>
  )
}

export function GroupSpecialUsableRulesEditor(
  props: GroupSpecialUsableRulesEditorProps
) {
  const { t } = useTranslation()
  const [rules, setRules] = useState<Rule[]>(() =>
    flattenRules(safeParseJson(props.value))
  )
  const [newGroupName, setNewGroupName] = useState('')
  const [search, setSearch] = useState('')
  const [expanded, setExpanded] = useState(new Set<string>())

  const { onChange } = props
  const emitChange = useCallback(
    (newRules: Rule[]) => {
      setRules(newRules)
      onChange(serializeRules(newRules))
    },
    [onChange]
  )

  const updateRule = useCallback(
    (id: string, field: keyof Rule, val: string) => {
      emitChange(
        rules.map((r) => {
          if (r._id !== id) return r
          const updated = { ...r, [field]: val }
          if (field === 'op' && val === OP_REMOVE)
            updated.description = 'remove'
          else if (field === 'op' && r.op === OP_REMOVE && val !== OP_REMOVE) {
            if (updated.description === 'remove') updated.description = ''
          }
          return updated
        })
      )
    },
    [rules, emitChange]
  )

  const removeRule = useCallback(
    (id: string) => emitChange(rules.filter((r) => r._id !== id)),
    [rules, emitChange]
  )

  const removeGroup = useCallback(
    (groupName: string) =>
      emitChange(rules.filter((r) => r.userGroup !== groupName)),
    [rules, emitChange]
  )

  const addRuleToGroup = useCallback(
    (groupName: string) => {
      setExpanded((current) => new Set(current).add(groupName))
      emitChange([
        ...rules,
        {
          _id: uid(),
          userGroup: groupName,
          op: OP_APPEND,
          targetGroup: '',
          description: '',
        },
      ])
    },
    [rules, emitChange]
  )

  const addNewGroup = useCallback(() => {
    const name = rules.some((rule) => rule.userGroup === newGroupName)
      ? newGroupName
      : newGroupName.trim()
    if (!name) return
    setSearch('')
    setExpanded((current) => new Set(current).add(name))
    if (!rules.some((rule) => rule.userGroup === name)) addRuleToGroup(name)
    setNewGroupName('')
  }, [rules, addRuleToGroup, newGroupName])

  const grouped = useMemo(() => {
    const map: Record<string, Rule[]> = Object.create(null)
    const order: string[] = []
    for (const r of rules) {
      if (!r.userGroup) continue
      if (!map[r.userGroup]) {
        map[r.userGroup] = []
        order.push(r.userGroup)
      }
      map[r.userGroup].push(r)
    }
    return order.map((name) => ({ name, items: map[name] }))
  }, [rules])

  return (
    <Card className={sectionCardClassName}>
      <CardHeader className={sectionHeaderClassName}>
        <CardTitle>{t('Special usable group rules')}</CardTitle>
        <CardDescription>
          {t(
            'Define per-group rules to add, remove, or append selectable groups for specific user groups.'
          )}
        </CardDescription>
      </CardHeader>
      <CardContent>
        <div className='space-y-3'>
          <Input
            value={search}
            onChange={(event) => setSearch(event.target.value)}
            placeholder={t('Search user group or target group')}
            aria-label={t('Search user group or target group')}
          />
          {grouped.length === 0 ? (
            <p className='text-muted-foreground py-4 text-center text-sm'>
              {t('No rules yet. Add a group below to get started.')}
            </p>
          ) : (
            grouped
              .filter((group) =>
                (
                  group.name +
                  ' ' +
                  group.items
                    .map((item) => item.targetGroup + ' ' + item.description)
                    .join(' ')
                )
                  .toLowerCase()
                  .includes(search.toLowerCase())
              )
              .map((group) => (
                <GroupSection
                  key={group.name}
                  groupName={group.name}
                  items={group.items}
                  pricingGroups={props.pricingGroups}
                  targetNames={rules.map((rule) => rule.targetGroup)}
                  open={expanded.has(group.name)}
                  onOpenChange={(open) =>
                    setExpanded((current) => {
                      const next = new Set(current)
                      if (open) next.add(group.name)
                      else next.delete(group.name)
                      return next
                    })
                  }
                  onUpdate={updateRule}
                  onRemove={removeRule}
                  onAdd={addRuleToGroup}
                  onRemoveGroup={removeGroup}
                />
              ))
          )}

          <div className='flex flex-wrap items-start justify-center gap-2 pt-2'>
            <div className='min-w-48 flex-1'>
              <GroupChoice
                id='special-user-group'
                value={newGroupName}
                onChange={setNewGroupName}
                groups={props.pricingGroups}
                legacyNames={grouped.map((group) => group.name)}
              />
            </div>
            <Button variant='outline' size='sm' onClick={addNewGroup}>
              <Plus className='mr-1 h-4 w-4' />
              {t('Add group rules')}
            </Button>
          </div>
        </div>
      </CardContent>
    </Card>
  )
}
