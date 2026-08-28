import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { HierarchySquare02Icon, RefreshIcon } from '@hugeicons/core-free-icons'
import { HugeiconsIcon } from '@hugeicons/react'
import { useTranslation } from 'react-i18next'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import {
  Empty,
  EmptyDescription,
  EmptyHeader,
  EmptyTitle,
} from '@/components/ui/empty'
import { Input } from '@/components/ui/input'
import { Spinner } from '@/components/ui/spinner'
import { SectionPageLayout } from '@/components/layout'
import { AgentEditDialog } from './admin-dialogs'
import { AdminAgentCustomersDrawer } from './admin-customers-drawer'
import { getAgents, type AgentSummary } from './api'

const PAGE_SIZE = 10

export function AgentManagement() {
  const { t } = useTranslation()
  const [page, setPage] = useState(1)
  const [selectedAgent, setSelectedAgent] = useState<AgentSummary | null>(null)
  const [customersAgent, setCustomersAgent] = useState<AgentSummary | null>(null)
  const [keyword, setKeyword] = useState('')
  const query = useQuery({
    queryKey: ['admin-agents', page, keyword],
    queryFn: () => getAgents(page, PAGE_SIZE, keyword),
  })
  const items = query.data?.data?.items ?? []
  const total = query.data?.data?.total ?? 0
  const totalPages = Math.max(1, Math.ceil(total / PAGE_SIZE))

  return (
    <SectionPageLayout>
      <SectionPageLayout.Title>{t('Agent Pricing')}</SectionPageLayout.Title>
      <SectionPageLayout.Content>
        <div className='flex flex-col gap-4'>
          <Card>
            <CardHeader>
              <CardTitle>{t('Agent group pricing')}</CardTitle>
              <CardDescription>
                {t('Set the agent cost multiplier. Customer prices cannot be lower than this value.')}
              </CardDescription>
            </CardHeader>
            <CardContent>
              <div className='flex flex-col gap-2 sm:flex-row'>
                <Input
                  aria-label={t('Search agents')}
                  placeholder={t('Search agents')}
                  value={keyword}
                  onChange={(event) => {
                    setPage(1)
                    setKeyword(event.target.value)
                  }}
                />
                <Button variant='outline' onClick={() => query.refetch()}>
                  <HugeiconsIcon icon={RefreshIcon} data-icon='inline-start' />
                  {t('Refresh')}
                </Button>
              </div>
            </CardContent>
          </Card>
          <Card>
            <CardContent className='p-0'>
              {query.isLoading ? (
                <div className='flex justify-center p-12'>
                  <Spinner />
                </div>
              ) : items.length === 0 ? (
                <Empty>
                  <EmptyHeader>
                    <EmptyTitle>{t('No agents found')}</EmptyTitle>
                    <EmptyDescription>
                      {t('Create an agent from User Management.')}
                    </EmptyDescription>
                  </EmptyHeader>
                </Empty>
              ) : (
                <div className='divide-y'>
                  {items.map((agent) => (
                    <div
                      className='flex flex-col gap-4 p-5 lg:flex-row lg:items-center lg:justify-between'
                      key={agent.id}
                    >
                      <div className='flex min-w-0 items-start gap-3'>
                        <div className='bg-muted flex size-10 shrink-0 items-center justify-center rounded-lg'>
                          <HugeiconsIcon
                            icon={HierarchySquare02Icon}
                            aria-hidden='true'
                          />
                        </div>
                        <div className='min-w-0'>
                          <div className='flex flex-wrap items-center gap-2'>
                            <span className='font-medium'>
                              {agent.display_name || agent.username}
                            </span>
                            <Badge
                              variant={
                                agent.status === 1 ? 'secondary' : 'outline'
                              }
                            >
                              {agent.status === 1
                                ? t('Enabled')
                                : t('Disabled')}
                            </Badge>
                          </div>
                          <p className='text-muted-foreground mt-1 text-sm'>
                            {agent.username} · {t('Customers')}{' '}
                            {agent.customer_count}
                          </p>
                          <div className='mt-3 flex max-h-16 flex-wrap gap-2 overflow-hidden'>
                            {Object.entries(agent.group_ratios ?? {}).slice(0, 6).map(([group, ratio]) => (
                              <Badge key={group} variant='outline' className='max-w-44 truncate'>
                                {group}: {ratio}
                              </Badge>
                            ))}
                            {Object.keys(agent.group_ratios ?? {}).length > 6 && (
                              <Badge variant='secondary'>
                                +{Object.keys(agent.group_ratios ?? {}).length - 6}
                              </Badge>
                            )}
                          </div>
                        </div>
                      </div>
                      <div className='shrink-0'>
                        <div className='flex flex-wrap justify-end gap-2'>
                          <Button
                            variant='outline'
                            onClick={() => setCustomersAgent(agent)}
                          >
                            {t('View customers')} ({agent.customer_count})
                          </Button>
                          <Button
                            variant='outline'
                            onClick={() => setSelectedAgent(agent)}
                          >
                            {t('Edit group pricing')}
                          </Button>
                        </div>
                      </div>
                    </div>
                  ))}
                </div>
              )}
              <div className='flex shrink-0 items-center justify-between border-t p-4'>
                <Button
                  size='sm'
                  variant='outline'
                  disabled={page <= 1}
                  onClick={() => setPage((value) => value - 1)}
                >
                  {t('Previous page')}
                </Button>
                <span className='text-muted-foreground text-sm'>
                  {page} / {totalPages}
                </span>
                <Button
                  size='sm'
                  variant='outline'
                  disabled={page >= totalPages}
                  onClick={() => setPage((value) => value + 1)}
                >
                  {t('Next page')}
                </Button>
              </div>
            </CardContent>
          </Card>
        </div>
        {selectedAgent && (
          <AgentEditDialog
            key={selectedAgent.id}
            agent={selectedAgent}
            open
            onOpenChange={(open) => !open && setSelectedAgent(null)}
          />
        )}
        {customersAgent && (
          <AdminAgentCustomersDrawer
            key={customersAgent.id}
            agentId={customersAgent.id}
            agentName={customersAgent.display_name || customersAgent.username}
            groupRatios={customersAgent.group_ratios ?? {}}
            open
            onOpenChange={(open) => !open && setCustomersAgent(null)}
          />
        )}
      </SectionPageLayout.Content>
    </SectionPageLayout>
  )
}
