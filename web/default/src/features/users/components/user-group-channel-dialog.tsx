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
import { useQuery } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Skeleton } from '@/components/ui/skeleton'
import {
  getUserGroupChannelPreferences,
  updateUserGroupChannelPreferences,
} from '../api'
import { UserChannelPriorityEditor } from './user-channel-priority-editor'

export function UserGroupChannelDialog({
  userId,
  username,
  open,
  onOpenChange,
}: {
  userId: number
  username: string
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  const { t } = useTranslation()
  const [search, setSearch] = useState('')
  const [preferences, setPreferences] = useState<Record<
    string,
    number[]
  > | null>(null)
  const [saving, setSaving] = useState(false)
  const { data, isPending, isError, refetch } = useQuery({
    queryKey: ['user-group-channel-preferences', userId],
    queryFn: () => getUserGroupChannelPreferences(userId),
    enabled: open,
    staleTime: 0,
  })
  const details = data?.success ? data.data : undefined
  const selected = preferences ?? details?.preferences ?? {}
  const query = search.trim().toLowerCase()
  const visibleGroups = Object.keys(details?.groups ?? {})
    .sort()
    .filter(
      (group) =>
        group.toLowerCase().includes(query) ||
        details?.groups[group]?.toLowerCase().includes(query)
    )
  const save = async () => {
    setSaving(true)
    try {
      const response = await updateUserGroupChannelPreferences(userId, selected)
      if (!response.success) {
        toast.error(response.message || t('Update failed'))
        return
      }
      toast.success(t('Saved successfully'))
      await refetch()
      onOpenChange(false)
    } catch {
      toast.error(t('Update failed'))
    } finally {
      setSaving(false)
    }
  }
  return (
    <Dialog
      open={open}
      onOpenChange={(value) => {
        if (!saving) {
          onOpenChange(value)
        }
      }}
    >
      <DialogContent className='flex max-h-[85vh] flex-col overflow-hidden sm:max-w-lg'>
        <DialogHeader>
          <DialogTitle>
            {t('Group preferred channels')} · {username}
          </DialogTitle>
          <DialogDescription>
            {t(
              'Try this user’s preferred channels in order within each group, then fall back to normal channel priorities.'
            )}
          </DialogDescription>
        </DialogHeader>
        {isPending ? (
          <Skeleton className='h-32 w-full' />
        ) : isError || !details ? (
          <div role='alert' className='flex flex-col gap-2'>
            <p>{data?.message || t('Load failed')}</p>
            <Button
              type='button'
              variant='outline'
              onClick={() => void refetch()}
            >
              {t('Retry')}
            </Button>
          </div>
        ) : (
          <div className='flex min-h-0 flex-col gap-4'>
            <Input
              value={search}
              onChange={(event) => setSearch(event.target.value)}
              placeholder={t('Search groups...')}
              aria-label={t('Search groups...')}
              disabled={saving}
              className='shrink-0'
            />
            <div className='flex max-h-[min(45vh,24rem)] min-h-0 flex-col gap-4 overflow-y-auto pr-1'>
              {visibleGroups.length === 0 && (
                <p
                  role='status'
                  className='text-muted-foreground py-6 text-center text-sm'
                >
                  {t('No group found.')}
                </p>
              )}
              {visibleGroups.map((group) => {
                const channels = details.channels.filter((channel) =>
                  channel.group.split(',').includes(group)
                )
                return (
                  <UserChannelPriorityEditor
                    key={group}
                    group={group}
                    channels={channels}
                    value={selected[group] ?? []}
                    disabled={saving}
                    onChange={(value) => {
                      const updated = { ...selected }
                      if (value.length === 0) delete updated[group]
                      else updated[group] = value
                      setPreferences(updated)
                    }}
                  />
                )
              })}
            </div>
            <Button
              type='button'
              variant='outline'
              disabled={saving}
              onClick={() => setPreferences({})}
            >
              {t('Clear channel preferences')}
            </Button>
          </div>
        )}
        <DialogFooter>
          <Button
            type='button'
            variant='outline'
            disabled={saving}
            onClick={() => onOpenChange(false)}
          >
            {t('Close')}
          </Button>
          <Button
            type='button'
            disabled={saving || !details || isPending || isError}
            onClick={() => void save()}
          >
            {saving ? t('Saving...') : t('Save changes')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
