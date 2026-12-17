import { ChevronDown, ChevronUp } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { stepRatio } from '@/lib/ratio-step'
import { cn } from '@/lib/utils'
import { Input } from '@/components/ui/input'

type RatioInputProps = {
  value: string
  onValueChange: (value: string) => void
  label: string
  id?: string
  name?: string
  min?: number
  max?: number
  inherited?: number
  placeholder?: string
  disabled?: boolean
  required?: boolean
  className?: string
}

export function RatioInput(props: RatioInputProps) {
  const { t } = useTranslation()
  const min = props.min ?? 0
  const effective = Number(props.value || props.inherited || 0)
  const change = (direction: 1 | -1) => {
    const next = stepRatio(props.value, direction, props)
    if (next !== props.value) props.onValueChange(next)
  }
  return (
    <span
      className={cn(
        'relative inline-flex min-w-0 items-center',
        props.className
      )}
    >
      <Input
        id={props.id}
        name={props.name}
        aria-label={props.label}
        type='number'
        step='any'
        inputMode='decimal'
        min={min}
        max={props.max}
        disabled={props.disabled}
        required={props.required}
        className='[appearance:textfield] pe-8 [&::-webkit-inner-spin-button]:appearance-none [&::-webkit-outer-spin-button]:appearance-none'
        placeholder={
          props.inherited == null ? props.placeholder : String(props.inherited)
        }
        value={props.value}
        onChange={(event) => props.onValueChange(event.currentTarget.value)}
        onKeyDown={(event) => {
          if (event.key !== 'ArrowUp' && event.key !== 'ArrowDown') return
          event.preventDefault()
          change(event.key === 'ArrowUp' ? 1 : -1)
        }}
      />
      <span className='absolute inset-y-px end-1 grid w-6 grid-rows-2'>
        {([1, -1] as const).map((direction) => {
          const up = direction === 1
          const Icon = up ? ChevronUp : ChevronDown
          const limit = up ? effective === props.max : effective === min
          return (
            <button
              key={direction}
              type='button'
              tabIndex={-1}
              className='text-muted-foreground hover:bg-muted hover:text-foreground grid place-items-center rounded-sm disabled:opacity-35'
              aria-label={
                up
                  ? t('Increase ratio for {{name}}', { name: props.label })
                  : t('Decrease ratio for {{name}}', { name: props.label })
              }
              disabled={props.disabled || limit}
              onClick={() => change(direction)}
            >
              <Icon className='size-3.5' aria-hidden='true' />
            </button>
          )
        })}
      </span>
    </span>
  )
}
