import { useState } from 'react'
import { ArrowLeftRight, Check, ChevronsUpDown } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Button } from '@/components/ui/button'
import {
  Popover,
  PopoverContent,
  PopoverTitle,
  PopoverTrigger,
} from '@/components/ui/popover'
import { PaginatedGroups } from './group-pagination'

export function GroupPicker({
  value,
  label,
  options,
  iconOnly,
  disabled,
  onChange,
}: {
  value: string | null
  label: string
  options: { key: string; name: string }[]
  iconOnly?: boolean
  disabled?: boolean
  onChange: (key: string) => void | Promise<unknown>
}) {
  const { t } = useTranslation()
  const [open, setOpen] = useState(false)
  const selected = options.find((option) => option.key === value)
  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger
        render={
          <Button
            type='button'
            variant={iconOnly ? 'ghost' : 'outline'}
            size={iconOnly ? 'icon-sm' : 'lg'}
            className={
              iconOnly
                ? 'text-muted-foreground'
                : 'max-w-full justify-between font-normal'
            }
            disabled={disabled}
            aria-label={label}
            title={iconOnly ? t('Switch user group') : selected?.name}
          />
        }
      >
        {iconOnly ? (
          <ArrowLeftRight aria-hidden='true' />
        ) : (
          <>
            <span className='min-w-0 truncate'>{selected?.name ?? label}</span>
            <ChevronsUpDown
              className='text-muted-foreground'
              aria-hidden='true'
            />
          </>
        )}
      </PopoverTrigger>
      <PopoverContent
        align='start'
        className='w-72 max-w-[calc(100vw-2rem)]'
        aria-busy={disabled}
      >
        <PopoverTitle>{iconOnly ? t('Switch user group') : label}</PopoverTitle>
        <PaginatedGroups
          groups={options}
          pageSize={6}
          keywords={({ key, name }) => `${name} ${key}`}
        >
          {(visible) => (
            <div className='grid gap-0.5'>
              {visible.map((option) => (
                <Button
                  key={option.key}
                  type='button'
                  variant={option.key === value ? 'secondary' : 'ghost'}
                  disabled={disabled}
                  aria-pressed={option.key === value}
                  className='w-full justify-start'
                  onClick={async () => {
                    if (option.key === value) {
                      setOpen(false)
                      return
                    }
                    try {
                      await onChange(option.key)
                      setOpen(false)
                    } catch {
                      // The caller reports the failed mutation; keep the picker open.
                    }
                  }}
                >
                  <span
                    className='min-w-0 flex-1 truncate text-start'
                    title={option.name}
                  >
                    {option.name}
                  </span>
                  {option.key === value && <Check aria-hidden='true' />}
                </Button>
              ))}
            </div>
          )}
        </PaginatedGroups>
      </PopoverContent>
    </Popover>
  )
}
