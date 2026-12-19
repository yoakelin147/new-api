import type { ReactNode } from 'react'
import { cn } from '@/lib/utils'

export function AgentPage(props: {
  children: ReactNode
  wide?: boolean
  fill?: boolean
}) {
  return (
    <section
      id='content'
      aria-labelledby='agent-page-title'
      tabIndex={0}
      className='focus-visible:outline-ring min-h-0 min-w-0 flex-1 [scrollbar-gutter:stable] overflow-x-hidden overflow-y-auto focus-visible:-outline-offset-2'
    >
      <div
        className={cn(
          '@container/org mx-auto w-full min-w-0 gap-4 p-3 sm:p-4 lg:p-5',
          props.wide ? 'max-w-[1620px]' : 'max-w-7xl',
          props.fill
            ? 'flex h-full min-h-[32rem] max-w-none flex-col gap-3'
            : 'grid grid-cols-1 content-start'
        )}
      >
        {props.children}
      </div>
    </section>
  )
}
