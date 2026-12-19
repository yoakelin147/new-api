import { useState } from 'react'
import { useMutation } from '@tanstack/react-query'
import { Pencil, Plus, SlidersHorizontal, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetFooter,
  SheetHeader,
  SheetTitle,
} from '@/components/ui/sheet'
import {
  sideDrawerContentClassName,
  sideDrawerFooterClassName,
  sideDrawerFormClassName,
  sideDrawerHeaderClassName,
} from '@/components/drawer-layout'
import { RatioInput } from '@/components/ratio-input'
import { request, showAgentActionError } from './api'
import { PaginatedGroups } from './group-pagination'
import { collectGroupRates } from './group-rates'

export type AgentUserGroup = {
  name: string
  description?: string
  ratios: Record<string, number> | null
}

type GroupPolicy = { cost: number }

export type AgentProfile = {
  quota: number
  groups: Record<string, GroupPolicy>
  public_groups?: Record<string, GroupPolicy>
  default_group: string
  default_group_available: boolean
  user_groups?: Record<string, AgentUserGroup>
}

export function OrganizationGroups({
  profile,
  createOnly,
  onChange,
}: {
  profile: AgentProfile
  createOnly?: boolean
  onChange: (removedKey?: string) => void
}) {
  const { t } = useTranslation()
  const [editor, setEditor] = useState<{
    key: string
    group?: AgentUserGroup
    remove?: true
  } | null>(null)
  const [open, setOpen] = useState(false)
  const [rates, setRates] = useState<Record<string, string>>({})
  const groups = Object.entries(profile.user_groups ?? {}).sort(([a], [b]) =>
    a.localeCompare(b)
  )
  const publicGroups = Object.entries(profile.public_groups ?? {}).sort(
    ([a], [b]) => a.localeCompare(b)
  )
  const mutation = useMutation({
    mutationFn: async (form: FormData) => {
      if (!editor) return
      const endpoint = '/api/agents/user-groups'
      const url = editor.group
        ? `${endpoint}/${encodeURIComponent(editor.key)}`
        : endpoint
      if (editor.remove) {
        await request('delete', url)
        return editor.key
      }
      const ratios = collectGroupRates(
        publicGroups,
        (name, policy) => ({
          value: Object.hasOwn(rates, name) ? rates[name] : '',
          min: policy.cost,
        }),
        (name) => `${name} · ${t('Invalid rate')}`
      )
      await request(editor.group ? 'put' : 'post', url, {
        key: String(form.get('key') ?? ''),
        name: String(form.get('name') ?? ''),
        description: String(form.get('description') ?? ''),
        ratios,
      })
    },
    onError: showAgentActionError,
    onSuccess: (removedKey) => {
      if (editor?.group) setEditor(null)
      else setOpen(false)
      onChange(removedKey)
    },
  })
  const openEditor = (value: NonNullable<typeof editor>) => {
    mutation.reset()
    setRates(
      Object.fromEntries(
        publicGroups.flatMap(([name, policy]) => {
          const rate = value.group?.ratios?.[name]
          return rate == null
            ? []
            : [[name, String(Math.max(policy.cost, rate))]]
        })
      )
    )
    setEditor(value)
    setOpen(true)
  }

  let title = t('User group pricing')
  if (editor?.remove) title = t('Delete user group')
  else if (editor?.group) title = t('Edit user group')
  else if (editor) title = t('Create user group')
  let description = t(
    'User groups share customer rates without creating platform routes.'
  )
  if (editor) {
    description = editor.remove
      ? t('Move customers out of this group before deleting it.')
      : t(
          'Leave a rate blank to use the contract rate. Custom rates cannot be below it.'
        )
  }

  return (
    <>
      <div className='flex flex-wrap items-center gap-2'>
        <Button
          type='button'
          variant='outline'
          onClick={() => openEditor({ key: '' })}
        >
          <Plus aria-hidden='true' />
          {t('Create user group')}
        </Button>
        {!createOnly && (
          <Button type='button' variant='outline' onClick={() => setOpen(true)}>
            <SlidersHorizontal aria-hidden='true' />
            {t('User group pricing')}
          </Button>
        )}
      </div>
      <Sheet
        open={open}
        onOpenChange={(next) => {
          if (!mutation.isPending) setOpen(next)
        }}
        onOpenChangeComplete={(next) => {
          if (!next) setEditor(null)
        }}
      >
        <SheetContent className={sideDrawerContentClassName('sm:max-w-xl')}>
          <SheetHeader className={sideDrawerHeaderClassName('pe-12 sm:pe-12')}>
            <SheetTitle>
              {title}
              {editor?.group && ` · ${editor.group.name}`}
            </SheetTitle>
            <SheetDescription>{description}</SheetDescription>
          </SheetHeader>
          {!editor ? (
            <div className={sideDrawerFormClassName('gap-3')}>
              <PaginatedGroups
                groups={groups}
                keywords={([key, group]) => `${group.name} ${key}`}
              >
                {(visible) => (
                  <ul className='divide-border/70 divide-y rounded-xl border px-3'>
                    {visible.map(([key, group]) => (
                      <li
                        key={key}
                        className='flex flex-wrap items-center justify-between gap-2 py-3'
                      >
                        <div className='min-w-0'>
                          <p className='font-medium wrap-break-word'>
                            {group.name}
                          </p>
                          <p className='text-muted-foreground font-mono text-xs wrap-break-word'>
                            {key}
                          </p>
                          {group.description && (
                            <p className='text-muted-foreground mt-1 text-sm wrap-break-word'>
                              {group.description}
                            </p>
                          )}
                          <p className='text-muted-foreground mt-1 text-xs'>
                            {t('Custom rates')}:{' '}
                            {Object.keys(group.ratios ?? {}).length}
                          </p>
                        </div>
                        <div className='flex flex-wrap gap-1'>
                          <Button
                            type='button'
                            size='sm'
                            variant='outline'
                            onClick={() => openEditor({ key, group })}
                          >
                            <Pencil aria-hidden='true' />
                            {t('Edit pricing')}
                          </Button>
                          <Button
                            type='button'
                            size='sm'
                            variant='ghost'
                            onClick={() =>
                              openEditor({ key, group, remove: true })
                            }
                          >
                            <Trash2 aria-hidden='true' />
                            {t('Delete')}
                          </Button>
                        </div>
                      </li>
                    ))}
                  </ul>
                )}
              </PaginatedGroups>
            </div>
          ) : (
            <form
              id='organization-group-editor'
              className={sideDrawerFormClassName('gap-4')}
              onSubmit={(event) => {
                event.preventDefault()
                mutation.mutate(new FormData(event.currentTarget))
              }}
            >
              {!editor.remove && (
                <>
                  <Label className='grid gap-2'>
                    {t('Group identifier')}
                    <Input
                      name='key'
                      defaultValue={editor.key}
                      readOnly={!!editor.group}
                      required
                      maxLength={32}
                      pattern='[a-z0-9][a-z0-9._\-]{0,31}'
                      placeholder='vip-customers'
                    />
                  </Label>
                  <Label className='grid gap-2'>
                    {t('Group name')}
                    <Input
                      name='name'
                      defaultValue={editor.group?.name}
                      required
                      maxLength={40}
                    />
                  </Label>
                  <Label className='grid gap-2'>
                    {t('Description')}
                    <Input
                      name='description'
                      defaultValue={editor.group?.description}
                      maxLength={200}
                    />
                  </Label>
                  <PaginatedGroups
                    groups={publicGroups}
                    keywords={([name]) => name}
                  >
                    {(visible) => (
                      <div className='divide-border/70 divide-y rounded-xl border px-3'>
                        {visible.map(([name, policy]) => (
                          <div
                            key={name}
                            className='flex min-w-0 items-center justify-between gap-4 py-3'
                          >
                            <Label
                              htmlFor={`ratio:${name}`}
                              className='grid min-w-0 gap-1'
                            >
                              <span className='block font-medium break-all'>
                                {name}
                              </span>
                              <small className='text-muted-foreground font-normal'>
                                {t('Contract rate')} {policy.cost}×
                              </small>
                            </Label>
                            <RatioInput
                              className='w-28 shrink-0 font-mono tabular-nums'
                              id={`ratio:${name}`}
                              label={name}
                              name={`ratio:${name}`}
                              min={policy.cost}
                              max={1000}
                              inherited={policy.cost}
                              value={
                                Object.hasOwn(rates, name) ? rates[name] : ''
                              }
                              onValueChange={(value) => {
                                setRates((draft) => ({
                                  ...draft,
                                  [name]: value,
                                }))
                              }}
                            />
                          </div>
                        ))}
                      </div>
                    )}
                  </PaginatedGroups>
                </>
              )}
            </form>
          )}
          {editor && (
            <SheetFooter className={sideDrawerFooterClassName()}>
              <Button
                type='button'
                variant='outline'
                disabled={mutation.isPending}
                onClick={() => {
                  if (editor.group) setEditor(null)
                  else setOpen(false)
                }}
              >
                {t(editor.group ? 'Back' : 'Cancel')}
              </Button>
              <Button
                type='submit'
                form='organization-group-editor'
                variant={editor.remove ? 'destructive' : 'default'}
                disabled={mutation.isPending}
              >
                {t(editor.remove ? 'Delete' : 'Save')}
              </Button>
            </SheetFooter>
          )}
        </SheetContent>
      </Sheet>
    </>
  )
}
