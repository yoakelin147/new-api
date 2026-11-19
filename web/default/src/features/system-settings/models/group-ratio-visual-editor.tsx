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
import { useState, useMemo, memo } from 'react'
import { Pencil, Plus, Trash2, GripVertical, ChevronDown } from 'lucide-react'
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
import { Label } from '@/components/ui/label'
import { StaticDataTable } from '@/components/data-table'
import { Dialog } from '@/components/dialog'
import { safeJsonParse } from '../utils/json-parser'
import { GroupChoice } from './group-choice'
import {
  readRegisteredPricingGroups,
  type PricingGroup,
} from './group-pricing-data'
import { PricingGroupsTable } from './pricing-groups-table'

type GroupRatioVisualEditorProps = {
  groupRatio: string
  topupGroupRatio: string
  userUsableGroups: string
  groupGroupRatio: string
  autoGroups: string
  section?: 'groups' | 'topup' | 'overrides' | 'auto'
  disabled?: boolean
  savedGroupRatio?: string
  savedUserUsableGroups?: string
  onChange: (field: string, value: string) => void
}

type SimpleGroup = {
  name: string
  value: string
}

type GroupOverride = {
  targetGroup: string
  ratio: number
}

const sectionCardClassName =
  'relative shadow-sm ring-0 before:pointer-events-none before:absolute before:inset-0 before:rounded-xl before:border before:border-border/90'
const sectionHeaderClassName = 'border-b bg-muted/20'

export const GroupRatioVisualEditor = memo(function GroupRatioVisualEditor({
  groupRatio,
  topupGroupRatio,
  userUsableGroups,
  groupGroupRatio,
  autoGroups,
  section = 'groups',
  disabled,
  savedGroupRatio,
  savedUserUsableGroups,
  onChange,
}: GroupRatioVisualEditorProps) {
  const { t } = useTranslation()
  const [searches, setSearches] = useState<Record<string, string>>({})
  const search = (searches[section] ?? '').toLowerCase()
  const [simpleDialogOpen, setSimpleDialogOpen] = useState(false)
  const [simpleDialogType, setSimpleDialogType] = useState<
    'groupRatio' | 'topupGroupRatio' | null
  >(null)
  const [simpleEditData, setSimpleEditData] = useState<SimpleGroup | null>(null)

  const [autoGroupDialogOpen, setAutoGroupDialogOpen] = useState(false)
  const [autoGroupInput, setAutoGroupInput] = useState('')

  const [groupOverrideDialogOpen, setGroupOverrideDialogOpen] = useState(false)
  const [groupOverrideUserGroup, setGroupOverrideUserGroup] = useState<
    string | null
  >(null)
  const [groupOverrideEditData, setGroupOverrideEditData] =
    useState<GroupOverride | null>(null)

  const [userGroupDialogOpen, setUserGroupDialogOpen] = useState(false)
  const [userGroupInput, setUserGroupInput] = useState('')
  const [expandedGroups, setExpandedGroups] = useState(new Set<string>())
  const pricingGroups = useMemo(() => {
    try {
      return readRegisteredPricingGroups(groupRatio, userUsableGroups)
    } catch {
      return []
    }
  }, [groupRatio, userUsableGroups])

  // Parse topup group ratios
  const topupRatioList = useMemo(() => {
    const map = safeJsonParse<Record<string, number>>(topupGroupRatio, {
      fallback: {},
      context: 'topup group ratios',
    })
    return Object.entries(map).map(([name, value]) => ({
      name,
      value: String(value),
    }))
  }, [topupGroupRatio])

  // Parse auto groups
  const autoGroupsList = useMemo(() => {
    return safeJsonParse<string[]>(autoGroups, {
      fallback: [],
      context: 'auto groups',
    })
  }, [autoGroups])

  // Parse group-group ratios
  const groupGroupRatioList = useMemo(() => {
    const map = safeJsonParse<Record<string, Record<string, number>>>(
      groupGroupRatio,
      {
        fallback: {},
        context: 'group-group ratios',
      }
    )
    return Object.entries(map).map(([userGroup, overrides]) => ({
      userGroup,
      overrides: Object.entries(overrides).map(([targetGroup, ratio]) => ({
        targetGroup,
        ratio,
      })),
    }))
  }, [groupGroupRatio])

  // Simple group handlers (for groupRatio and topupGroupRatio)
  const handleSimpleAdd = (type: 'groupRatio' | 'topupGroupRatio') => {
    setSimpleDialogType(type)
    setSimpleEditData(null)
    setSimpleDialogOpen(true)
  }

  const handleSimpleEdit = (
    type: 'groupRatio' | 'topupGroupRatio',
    group: SimpleGroup
  ) => {
    setSimpleDialogType(type)
    setSimpleEditData(group)
    setSimpleDialogOpen(true)
  }

  const handleSimpleSave = (name: string, value: string) => {
    if (!simpleDialogType) return

    const fieldName =
      simpleDialogType === 'groupRatio' ? groupRatio : topupGroupRatio
    const map = safeJsonParse<Record<string, number>>(fieldName, {
      fallback: {},
      silent: true,
    })

    if (simpleEditData && simpleEditData.name !== name) {
      delete map[simpleEditData.name]
    }

    const field =
      simpleDialogType === 'groupRatio' ? 'GroupRatio' : 'TopupGroupRatio'
    onChange(field, JSON.stringify({ ...map, [name]: Number(value) }, null, 2))
    setSimpleDialogOpen(false)
  }

  const handleSimpleDelete = (
    type: 'groupRatio' | 'topupGroupRatio',
    name: string
  ) => {
    const fieldName = type === 'groupRatio' ? groupRatio : topupGroupRatio
    const map = safeJsonParse<Record<string, number>>(fieldName, {
      fallback: {},
      silent: true,
    })
    delete map[name]

    const field = type === 'groupRatio' ? 'GroupRatio' : 'TopupGroupRatio'
    onChange(field, JSON.stringify(map, null, 2))
  }

  // Auto groups handlers
  const handleAutoGroupAdd = () => {
    setAutoGroupInput('')
    setAutoGroupDialogOpen(true)
  }

  const handleAutoGroupSave = () => {
    if (!autoGroupInput.trim()) return

    const list = [...autoGroupsList, autoGroupInput.trim()]
    onChange('AutoGroups', JSON.stringify(list, null, 2))
    setAutoGroupDialogOpen(false)
  }

  const handleAutoGroupDelete = (index: number) => {
    const list = autoGroupsList.filter((_, i) => i !== index)
    onChange('AutoGroups', JSON.stringify(list, null, 2))
  }

  const handleAutoGroupMove = (index: number, direction: 'up' | 'down') => {
    const list = [...autoGroupsList]
    const newIndex = direction === 'up' ? index - 1 : index + 1

    if (newIndex < 0 || newIndex >= list.length) return
    ;[list[index], list[newIndex]] = [list[newIndex], list[index]]
    onChange('AutoGroups', JSON.stringify(list, null, 2))
  }

  // Group-group ratio handlers
  const handleUserGroupAdd = () => {
    setUserGroupInput('')
    setUserGroupDialogOpen(true)
  }

  const handleUserGroupSave = () => {
    if (!userGroupInput.trim()) return

    const map = safeJsonParse<Record<string, Record<string, number>>>(
      groupGroupRatio,
      {
        fallback: {},
        silent: true,
      }
    )

    const name = Object.hasOwn(map, userGroupInput)
      ? userGroupInput
      : userGroupInput.trim()
    if (!Object.hasOwn(map, name)) {
      onChange(
        'GroupGroupRatio',
        JSON.stringify({ ...map, [name]: {} }, null, 2)
      )
    }
    setSearches((current) => ({ ...current, overrides: name }))
    setExpandedGroups((current) => new Set([...current, name]))
    setUserGroupDialogOpen(false)
  }

  const handleUserGroupDelete = (userGroup: string) => {
    const map = safeJsonParse<Record<string, Record<string, number>>>(
      groupGroupRatio,
      {
        fallback: {},
        silent: true,
      }
    )
    delete map[userGroup]
    onChange('GroupGroupRatio', JSON.stringify(map, null, 2))
  }

  const handleOverrideAdd = (userGroup: string) => {
    setGroupOverrideUserGroup(userGroup)
    setGroupOverrideEditData(null)
    setGroupOverrideDialogOpen(true)
  }

  const handleOverrideEdit = (userGroup: string, override: GroupOverride) => {
    setGroupOverrideUserGroup(userGroup)
    setGroupOverrideEditData(override)
    setGroupOverrideDialogOpen(true)
  }

  const handleOverrideSave = (
    targetGroup: string,
    ratio: number,
    oldTargetGroup?: string
  ) => {
    if (!groupOverrideUserGroup) return

    const map = safeJsonParse<Record<string, Record<string, number>>>(
      groupGroupRatio,
      {
        fallback: {},
        silent: true,
      }
    )

    const overrides = { ...map[groupOverrideUserGroup] }
    if (oldTargetGroup && oldTargetGroup !== targetGroup) {
      delete overrides[oldTargetGroup]
    }

    onChange(
      'GroupGroupRatio',
      JSON.stringify(
        {
          ...map,
          [groupOverrideUserGroup]: { ...overrides, [targetGroup]: ratio },
        },
        null,
        2
      )
    )
    setGroupOverrideDialogOpen(false)
  }

  const handleOverrideDelete = (userGroup: string, targetGroup: string) => {
    const map = safeJsonParse<Record<string, Record<string, number>>>(
      groupGroupRatio,
      {
        fallback: {},
        silent: true,
      }
    )

    if (map[userGroup]) {
      delete map[userGroup][targetGroup]
      if (Object.keys(map[userGroup]).length === 0) {
        delete map[userGroup]
      }
    }

    onChange('GroupGroupRatio', JSON.stringify(map, null, 2))
  }

  return (
    <div className='space-y-4'>
      {section === 'groups' && (
        <PricingGroupsTable
          groupRatio={groupRatio}
          userUsableGroups={userUsableGroups}
          onChange={onChange}
          disabled={disabled}
          savedGroupRatio={savedGroupRatio}
          savedUserUsableGroups={savedUserUsableGroups}
        />
      )}

      {/* Topup Group Ratios */}
      {section === 'topup' && (
        <Card className={sectionCardClassName}>
          <CardHeader className={sectionHeaderClassName}>
            <CardTitle>{t('Top-up group ratios')}</CardTitle>
            <CardDescription>
              {t('Multipliers for recharge pricing based on user groups.')}
            </CardDescription>
          </CardHeader>
          <CardContent>
            <div className='space-y-4'>
              <Input
                value={searches.topup ?? ''}
                onChange={(event) =>
                  setSearches((current) => ({
                    ...current,
                    topup: event.target.value,
                  }))
                }
                placeholder={t('Search group names...')}
                aria-label={t('Search group names...')}
              />
              <Button
                onClick={() => handleSimpleAdd('topupGroupRatio')}
                size='sm'
              >
                <Plus className='mr-2 h-4 w-4' />
                {t('Add group')}
              </Button>
              {topupRatioList.length > 0 && (
                <StaticDataTable
                  data={topupRatioList.filter((group) =>
                    group.name.toLowerCase().includes(search)
                  )}
                  getRowKey={(group) => group.name}
                  columns={[
                    {
                      id: 'group',
                      header: t('Group name'),
                      cellClassName: 'font-medium',
                      cell: (group) => group.name,
                    },
                    {
                      id: 'multiplier',
                      header: t('Multiplier'),
                      cell: (group) => group.value,
                    },
                    {
                      id: 'actions',
                      header: t('Actions'),
                      className: 'text-right',
                      cellClassName: 'text-right',
                      cell: (group) => (
                        <div className='flex justify-end gap-2'>
                          <Button
                            variant='ghost'
                            size='sm'
                            onClick={() =>
                              handleSimpleEdit('topupGroupRatio', group)
                            }
                          >
                            <Pencil className='h-4 w-4' />
                          </Button>
                          <Button
                            variant='ghost'
                            size='sm'
                            onClick={() =>
                              handleSimpleDelete('topupGroupRatio', group.name)
                            }
                          >
                            <Trash2 className='h-4 w-4' />
                          </Button>
                        </div>
                      ),
                    },
                  ]}
                />
              )}
            </div>
          </CardContent>
        </Card>
      )}

      {/* Inter-group ratio overrides */}
      {section === 'overrides' && (
        <Card className={sectionCardClassName}>
          <CardHeader className={sectionHeaderClassName}>
            <CardTitle>{t('Inter-group ratio overrides')}</CardTitle>
            <CardDescription>
              {t(
                'Custom multipliers when specific user groups use specific token groups. Example: VIP users get 0.9x rate when using "edit_this" group tokens.'
              )}
            </CardDescription>
          </CardHeader>
          <CardContent>
            <div className='space-y-4'>
              <Input
                value={searches.overrides ?? ''}
                onChange={(event) =>
                  setSearches((current) => ({
                    ...current,
                    overrides: event.target.value,
                  }))
                }
                placeholder={t('Search user group or target group')}
                aria-label={t('Search user group or target group')}
              />
              <Button onClick={handleUserGroupAdd} size='sm'>
                <Plus className='mr-2 h-4 w-4' />
                {t('Add user group')}
              </Button>
              {groupGroupRatioList.length > 0 && (
                <div className='space-y-3'>
                  {groupGroupRatioList
                    .filter(
                      (group) =>
                        group.userGroup.toLowerCase().includes(search) ||
                        group.overrides.some((row) =>
                          row.targetGroup.toLowerCase().includes(search)
                        )
                    )
                    .map((userGroupData) => (
                      <Collapsible
                        key={userGroupData.userGroup}
                        open={expandedGroups.has(userGroupData.userGroup)}
                        onOpenChange={(open) =>
                          setExpandedGroups((current) => {
                            const next = new Set(current)
                            if (open) next.add(userGroupData.userGroup)
                            else next.delete(userGroupData.userGroup)
                            return next
                          })
                        }
                      >
                        <div className='rounded-lg border'>
                          <div className='flex items-center justify-between p-4'>
                            <div className='flex items-center gap-2'>
                              <CollapsibleTrigger
                                render={<Button variant='ghost' size='sm' />}
                              >
                                <ChevronDown className='h-4 w-4' />
                              </CollapsibleTrigger>
                              <span className='font-semibold'>
                                {userGroupData.userGroup}
                              </span>
                              <span className='text-muted-foreground text-sm'>
                                {t('{{count}} override', {
                                  count: userGroupData.overrides.length,
                                })}
                              </span>
                            </div>
                            <div className='flex gap-2'>
                              <Button
                                variant='ghost'
                                size='sm'
                                onClick={() =>
                                  handleOverrideAdd(userGroupData.userGroup)
                                }
                              >
                                <Plus className='h-4 w-4' />
                              </Button>
                              <Button
                                variant='ghost'
                                size='sm'
                                onClick={() =>
                                  handleUserGroupDelete(userGroupData.userGroup)
                                }
                              >
                                <Trash2 className='h-4 w-4' />
                              </Button>
                            </div>
                          </div>
                          <CollapsibleContent>
                            {userGroupData.overrides.length > 0 && (
                              <div className='border-t'>
                                <StaticDataTable
                                  className='rounded-none border-0'
                                  data={userGroupData.overrides}
                                  getRowKey={(override) => override.targetGroup}
                                  columns={[
                                    {
                                      id: 'target-group',
                                      header: t('Target group'),
                                      cellClassName: 'font-medium',
                                      cell: (override) => override.targetGroup,
                                    },
                                    {
                                      id: 'ratio',
                                      header: t('Ratio'),
                                      cell: (override) => override.ratio,
                                    },
                                    {
                                      id: 'actions',
                                      header: t('Actions'),
                                      className: 'text-right',
                                      cellClassName: 'text-right',
                                      cell: (override) => (
                                        <div className='flex justify-end gap-2'>
                                          <Button
                                            variant='ghost'
                                            size='sm'
                                            onClick={() =>
                                              handleOverrideEdit(
                                                userGroupData.userGroup,
                                                override
                                              )
                                            }
                                          >
                                            <Pencil className='h-4 w-4' />
                                          </Button>
                                          <Button
                                            variant='ghost'
                                            size='sm'
                                            onClick={() =>
                                              handleOverrideDelete(
                                                userGroupData.userGroup,
                                                override.targetGroup
                                              )
                                            }
                                          >
                                            <Trash2 className='h-4 w-4' />
                                          </Button>
                                        </div>
                                      ),
                                    },
                                  ]}
                                />
                              </div>
                            )}
                          </CollapsibleContent>
                        </div>
                      </Collapsible>
                    ))}
                </div>
              )}
            </div>
          </CardContent>
        </Card>
      )}

      {/* Auto Groups */}
      {section === 'auto' && (
        <Card className={sectionCardClassName}>
          <CardHeader className={sectionHeaderClassName}>
            <CardTitle>{t('Auto assignment order')}</CardTitle>
            <CardDescription>
              {t(
                'Priority order for automatic group assignment. New tokens rotate through this list.'
              )}
            </CardDescription>
          </CardHeader>
          <CardContent>
            <div className='space-y-4'>
              <Button onClick={handleAutoGroupAdd} size='sm'>
                <Plus className='mr-2 h-4 w-4' />
                {t('Add group')}
              </Button>
              {autoGroupsList.length > 0 && (
                <div className='space-y-2'>
                  {autoGroupsList.map((group, index) => (
                    <div
                      key={index}
                      className='flex items-center gap-2 rounded-md border p-3'
                    >
                      <GripVertical className='text-muted-foreground h-4 w-4' />
                      <span className='flex-1 font-medium'>{group}</span>
                      <div className='flex gap-1'>
                        <Button
                          variant='ghost'
                          size='sm'
                          disabled={index === 0}
                          onClick={() => handleAutoGroupMove(index, 'up')}
                        >
                          ↑
                        </Button>
                        <Button
                          variant='ghost'
                          size='sm'
                          disabled={index === autoGroupsList.length - 1}
                          onClick={() => handleAutoGroupMove(index, 'down')}
                        >
                          ↓
                        </Button>
                        <Button
                          variant='ghost'
                          size='sm'
                          onClick={() => handleAutoGroupDelete(index)}
                        >
                          <Trash2 className='h-4 w-4' />
                        </Button>
                      </div>
                    </div>
                  ))}
                </div>
              )}
            </div>
          </CardContent>
        </Card>
      )}

      {/* Simple Group Dialog */}
      {simpleDialogOpen && (
        <SimpleGroupDialog
          open={simpleDialogOpen}
          onOpenChange={setSimpleDialogOpen}
          onSave={handleSimpleSave}
          editData={simpleEditData}
          type={simpleDialogType}
          pricingGroups={pricingGroups}
          existingNames={topupRatioList.map((group) => group.name)}
        />
      )}

      {/* Auto Group Dialog */}
      <Dialog
        open={autoGroupDialogOpen}
        onOpenChange={setAutoGroupDialogOpen}
        title={t('Add auto group')}
        description={t('Add a group identifier to the auto assignment list.')}
        contentHeight='auto'
        bodyClassName='space-y-4'
        footer={
          <>
            <Button
              variant='outline'
              onClick={() => setAutoGroupDialogOpen(false)}
            >
              {t('Cancel')}
            </Button>
            <Button onClick={handleAutoGroupSave}>{t('Add')}</Button>
          </>
        }
      >
        <div className='space-y-4 py-4'>
          <div className='space-y-2'>
            <Label htmlFor='auto-assignment-group'>
              {t('Group identifier')}
            </Label>
            <GroupChoice
              id='auto-assignment-group'
              value={autoGroupInput}
              onChange={setAutoGroupInput}
              groups={pricingGroups}
              legacyNames={autoGroupsList}
            />
          </div>
        </div>
      </Dialog>

      {/* User Group Dialog */}
      <Dialog
        open={userGroupDialogOpen}
        onOpenChange={setUserGroupDialogOpen}
        title={t('Add user group')}
        description={t(
          'Select an existing user group or enter a custom name to configure overrides.'
        )}
        contentHeight='auto'
        bodyClassName='space-y-4'
        footer={
          <>
            <Button
              variant='outline'
              onClick={() => setUserGroupDialogOpen(false)}
            >
              {t('Cancel')}
            </Button>
            <Button onClick={handleUserGroupSave}>{t('Add')}</Button>
          </>
        }
      >
        <div className='space-y-4 py-4'>
          <div className='space-y-2'>
            <Label htmlFor='override-user-group'>{t('User group name')}</Label>
            <GroupChoice
              id='override-user-group'
              value={userGroupInput}
              onChange={setUserGroupInput}
              groups={pricingGroups}
              legacyNames={groupGroupRatioList.map((group) => group.userGroup)}
            />
          </div>
        </div>
      </Dialog>

      {/* Group Override Dialog */}
      {groupOverrideDialogOpen && (
        <GroupOverrideDialog
          open={groupOverrideDialogOpen}
          onOpenChange={setGroupOverrideDialogOpen}
          onSave={handleOverrideSave}
          editData={groupOverrideEditData}
          userGroup={groupOverrideUserGroup}
          pricingGroups={pricingGroups}
          existingTargets={
            groupGroupRatioList
              .find((group) => group.userGroup === groupOverrideUserGroup)
              ?.overrides.map((row) => row.targetGroup) ?? []
          }
        />
      )}
    </div>
  )
})

// Simple Group Dialog Component
type SimpleGroupDialogProps = {
  open: boolean
  onOpenChange: (open: boolean) => void
  onSave: (name: string, value: string) => void
  editData: SimpleGroup | null
  type: 'groupRatio' | 'topupGroupRatio' | null
  pricingGroups: PricingGroup[]
  existingNames: string[]
}

function SimpleGroupDialog({
  open,
  onOpenChange,
  onSave,
  editData,
  type,
  pricingGroups,
  existingNames,
}: SimpleGroupDialogProps) {
  const { t } = useTranslation()
  const [name, setName] = useState(editData?.name ?? '')
  const [value, setValue] = useState(editData?.value ?? '')
  const [error, setError] = useState('')

  const title = type === 'groupRatio' ? t('group ratio') : t('top-up ratio')

  const handleSave = () => {
    if (!name.trim() || !value.trim()) return
    if (!editData && existingNames.includes(name.trim())) {
      setError(t('Group name already exists'))
      return
    }
    if (!Number.isFinite(Number(value)) || Number(value) < 0) {
      setError(t('Ratio must be a non-negative number'))
      return
    }
    onSave(editData?.name ?? name.trim(), value.trim())
    setName('')
    setValue('')
  }

  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      title={
        editData
          ? t('Edit {{title}}', { title })
          : t('Add {{title}}', { title })
      }
      description={t('Configure the ratio for this group.')}
      contentHeight='auto'
      bodyClassName='space-y-4'
      footer={
        <>
          <Button variant='outline' onClick={() => onOpenChange(false)}>
            {t('Cancel')}
          </Button>
          <Button onClick={handleSave}>
            {editData ? t('Update') : t('Add')}
          </Button>
        </>
      }
    >
      <div className='space-y-4 py-4'>
        <div className='space-y-2'>
          <Label htmlFor='topup-ratio-group'>{t('Group name')}</Label>
          {editData ? (
            <Input id='topup-ratio-group' value={name} readOnly />
          ) : (
            <GroupChoice
              id='topup-ratio-group'
              value={name}
              onChange={setName}
              groups={pricingGroups}
              legacyNames={existingNames}
            />
          )}
        </div>
        <div className='space-y-2'>
          <Label htmlFor='topup-group-ratio'>{t('Ratio')}</Label>
          <Input
            value={value}
            id='topup-group-ratio'
            onChange={(e) => {
              const val = e.target.value
              if (val === '' || !isNaN(parseFloat(val))) {
                setValue(val)
              }
            }}
            placeholder='1.0'
          />
        </div>
        {error && (
          <p role='alert' className='text-destructive text-sm'>
            {error}
          </p>
        )}
      </div>
    </Dialog>
  )
}

// Group Override Dialog Component
type GroupOverrideDialogProps = {
  open: boolean
  onOpenChange: (open: boolean) => void
  onSave: (targetGroup: string, ratio: number, oldTargetGroup?: string) => void
  editData: GroupOverride | null
  userGroup: string | null
  pricingGroups: PricingGroup[]
  existingTargets: string[]
}

function GroupOverrideDialog({
  open,
  onOpenChange,
  onSave,
  editData,
  userGroup,
  pricingGroups,
  existingTargets,
}: GroupOverrideDialogProps) {
  const { t } = useTranslation()
  const [targetGroup, setTargetGroup] = useState(editData?.targetGroup ?? '')
  const [ratio, setRatio] = useState(editData ? String(editData.ratio) : '')
  const [error, setError] = useState('')

  const handleSave = () => {
    if (!targetGroup.trim() || !ratio.trim()) return
    const name = editData?.targetGroup ?? targetGroup.trim()
    if (existingTargets.includes(name) && editData?.targetGroup !== name) {
      setError(
        t('This target group already has an override. Edit the existing rule.')
      )
      return
    }
    const parsedRatio = Number(ratio)
    if (!Number.isFinite(parsedRatio) || parsedRatio < 0) {
      setError(t('Ratio must be a non-negative number'))
      return
    }

    onSave(name, parsedRatio, editData?.targetGroup)
    setTargetGroup('')
    setRatio('')
  }

  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      title={editData ? t('Edit ratio override') : t('Add ratio override')}
      description={
        userGroup
          ? t(
              'Configure a custom ratio for "{{userGroup}}" users when using a specific token group.',
              { userGroup }
            )
          : t(
              'Configure a custom ratio for when users use a specific token group.'
            )
      }
      contentHeight='auto'
      bodyClassName='space-y-4'
      footer={
        <>
          <Button variant='outline' onClick={() => onOpenChange(false)}>
            {t('Cancel')}
          </Button>
          <Button onClick={handleSave}>
            {editData ? t('Update') : t('Add')}
          </Button>
        </>
      }
    >
      <div className='space-y-4 py-4'>
        <div className='space-y-2'>
          <Label htmlFor='override-target-group'>{t('Target group')}</Label>
          {editData ? (
            <Input id='override-target-group' value={targetGroup} readOnly />
          ) : (
            <GroupChoice
              id='override-target-group'
              value={targetGroup}
              onChange={setTargetGroup}
              groups={pricingGroups}
              legacyNames={existingTargets}
            />
          )}
          <p className='text-muted-foreground text-xs'>
            {t('The token group that will have a custom ratio')}
          </p>
        </div>
        <div className='space-y-2'>
          <Label>{t('Ratio')}</Label>
          <Input
            value={ratio}
            onChange={(e) => {
              const val = e.target.value
              if (val === '' || !isNaN(parseFloat(val))) {
                setRatio(val)
              }
            }}
            placeholder='0.9'
          />
          <p className='text-muted-foreground text-xs'>
            {t('Multiplier applied when {{userGroup}} uses {{targetGroup}}', {
              userGroup: userGroup || t('this user group'),
              targetGroup: targetGroup || t('this token group'),
            })}
          </p>
        </div>
        {error && (
          <p role='alert' className='text-destructive text-sm'>
            {error}
          </p>
        )}
      </div>
    </Dialog>
  )
}
