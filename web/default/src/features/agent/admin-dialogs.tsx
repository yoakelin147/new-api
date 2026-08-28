import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Field, FieldDescription, FieldGroup, FieldLabel } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { Spinner } from '@/components/ui/spinner'
import { Sheet, SheetClose, SheetContent, SheetDescription, SheetFooter, SheetHeader, SheetTitle } from '@/components/ui/sheet'
import { SideDrawerSection, SideDrawerSectionHeader, sideDrawerContentClassName, sideDrawerFooterClassName, sideDrawerFormClassName, sideDrawerHeaderClassName } from '@/components/drawer-layout'
import { getAgentPricingGroups, updateAgent, type AgentPricingGroup, type AgentSummary } from './api'

interface AgentDialogProps {
  agent: AgentSummary
  open: boolean
  onOpenChange: (open: boolean) => void
}

export function AgentEditDialog({ agent, open, onOpenChange }: AgentDialogProps) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const groupsQuery = useQuery({ queryKey: ['agent-pricing-groups'], queryFn: getAgentPricingGroups, enabled: open })
  const groups = groupsQuery.data?.data ?? []
  const [search, setSearch] = useState('')
  const [ratios, setRatios] = useState<Record<string, string>>(() => Object.fromEntries(Object.entries(agent.group_ratios ?? {}).map(([group, ratio]) => [group, String(ratio)])))
  const [extraGroups, setExtraGroups] = useState<string[]>(() => agent.extra_groups ?? [])

  const visibleGroups = groups.filter((group) => {
    const query = search.trim().toLowerCase()
    return !query || group.name.toLowerCase().includes(query)
  })
  const platformRatios = Object.fromEntries(groups.map((group) => [group.name, group.platform_ratio]))
  const allowedGroupNames = new Set(groups.filter((group) => group.user_selectable || extraGroups.includes(group.name)).map((group) => group.name))
  const invalid = [...allowedGroupNames].some((group) => {
    const ratio = Number(ratios[group] ?? platformRatios[group])
    return !Number.isFinite(ratio) || ratio < 0 || ratio > 1000
  })
  const update = useMutation({
    mutationFn: () => updateAgent(agent.id, {
      group_ratios: Object.fromEntries([...allowedGroupNames].map((group) => [group, Number(ratios[group] ?? platformRatios[group])])),
      extra_groups: extraGroups,
    }),
    onSuccess: (response) => {
      if (!response.success) return toast.error(response.message)
      queryClient.invalidateQueries({ queryKey: ['admin-agents'] })
      toast.success(t('Agent group pricing updated'))
      onOpenChange(false)
    },
  })

  return (
    <Sheet open={open} onOpenChange={onOpenChange}>
      <SheetContent className={sideDrawerContentClassName('sm:max-w-[620px]')}>
        <SheetHeader className={sideDrawerHeaderClassName()}>
          <SheetTitle>{t('Edit group pricing')}</SheetTitle>
          <SheetDescription>{agent.display_name || agent.username}</SheetDescription>
        </SheetHeader>
        <form id='agent-group-pricing-form' className={sideDrawerFormClassName()} onSubmit={(event) => { event.preventDefault(); update.mutate() }}>
          <SideDrawerSection>
            <SideDrawerSectionHeader title={t('Agent cost multiplier')} description={t('Customer prices cannot be lower than the agent cost multiplier.')} />
            <Field>
              <FieldLabel htmlFor='agent-group-search'>{t('Search groups')}</FieldLabel>
              <Input id='agent-group-search' value={search} onChange={(event) => setSearch(event.target.value)} />
            </Field>
          </SideDrawerSection>
          <SideDrawerSection>
            <SideDrawerSectionHeader title={t('Available groups')} description={t('User-selectable groups are always available. Hidden groups require explicit assignment.')} />
            {groupsQuery.isLoading ? <div className='flex justify-center py-8'><Spinner /></div> : (
              <FieldGroup className='gap-3'>
                {visibleGroups.map((group: AgentPricingGroup) => {
                  const enabled = group.user_selectable || extraGroups.includes(group.name)
                  return <div key={group.name} className='border-border/60 flex items-center gap-3 rounded-md border p-3'>
                    {!group.user_selectable && <Checkbox checked={extraGroups.includes(group.name)} onCheckedChange={(checked) => setExtraGroups((current) => checked ? [...new Set([...current, group.name])] : current.filter((name) => name !== group.name))} />}
                    <div className='min-w-0 flex-1'>
                      <FieldLabel className='truncate'>{group.name}</FieldLabel>
                      <FieldDescription>{group.user_selectable ? t('User-selectable group') : t('Hidden group')}</FieldDescription>
                    </div>
                    <Input className='w-28' type='number' min='0' max='1000' step='0.01' disabled={!enabled} value={ratios[group.name] ?? String(group.platform_ratio)} onChange={(event) => setRatios((current) => ({ ...current, [group.name]: event.target.value }))} />
                  </div>
                })}
              </FieldGroup>
            )}
          </SideDrawerSection>
        </form>
        <SheetFooter className={sideDrawerFooterClassName()}>
          <SheetClose render={<Button variant='outline' />}>{t('Cancel')}</SheetClose>
          <Button form='agent-group-pricing-form' type='submit' disabled={update.isPending || invalid || groupsQuery.isLoading}>
            {update.isPending && <Spinner data-icon='inline-start' />}
            {t('Save')}
          </Button>
        </SheetFooter>
      </SheetContent>
    </Sheet>
  )
}
