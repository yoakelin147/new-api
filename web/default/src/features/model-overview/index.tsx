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
import { lazy, Suspense, useRef, useState } from 'react'
import {
  Activity,
  History,
  Layers,
  LoaderCircle,
  RefreshCw,
  Search,
  Tag,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { useDebounce } from '@/hooks/use-debounce'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from '@/components/ui/sheet'
import { Skeleton } from '@/components/ui/skeleton'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { SectionPageLayout } from '@/components/layout'
import { PageTransition } from '@/components/page-transition'
import {
  useModelPriceChanges,
  useOverviewPage,
  type GroupCatalog,
  type ModelQuote,
  type ModelPerformance,
  type PerformanceChart,
  type PerformanceKind,
  type PerformanceMetric,
  type PriceChange,
  type ResultsPage,
} from './api'
import {
  OverviewChangesTable,
  OverviewGroupSummary,
  OverviewGroupTable,
  OverviewPriceTable,
} from './catalog-panels'
import { OverviewGroupPicker } from './group-picker'
import { performanceMetrics } from './metrics'
import { overviewSelectClass, OverviewPagination } from './pagination'
import { ModelPerformanceChart } from './performance'
import { BasePrice, ChangedPrice } from './price'

const ModelPerformanceDetail = lazy(() =>
  import('./performance-detail').then((module) => ({
    default: module.ModelPerformanceDetail,
  }))
)

const initialPageSizes = {
  groups: 5,
  pricing: 10,
  performance: 8,
  changes: 10,
}
type OverviewTab = keyof typeof initialPageSizes

export function ModelOverview() {
  const { t, i18n } = useTranslation()
  const [tab, setTab] = useState<OverviewTab>('groups')
  const [search, setSearch] = useState({ value: '', revision: 0 })
  const [group, setGroup] = useState('')
  const [hours, setHours] = useState(24)
  const [kind, setKind] = useState<PerformanceKind>('relay')
  const [metric, setMetric] = useState<PerformanceMetric>('requests')
  const [selectedModel, setSelectedModel] = useState<ModelPerformance>()
  const [pagination, setPagination] = useState({ page: 1, keyword: '' })
  const [pageSizes, setPageSizes] = useState(initialPageSizes)
  const [details, setDetails] = useState<
    { quote: ModelQuote } | { change: PriceChange }
  >()
  const pricingTab = useRef<HTMLButtonElement>(null)
  const settled = useDebounce(search, 400)
  const keyword =
    settled.revision === search.revision ? settled.value.trim() : ''
  const pendingSearch = keyword !== search.value.trim()
  const page = pagination.keyword === keyword ? pagination.page : 1
  const setPage = (next: number) => setPagination({ page: next, keyword })
  const params = { p: page, page_size: pageSizes[tab], q: keyword }
  const active = (name: string) => !pendingSearch && tab === name
  const { unread, seen, markRead, refreshChanges } = useModelPriceChanges()
  const groups = useOverviewPage<GroupCatalog>(
    'groups',
    params,
    active('groups')
  )
  const pricing = useOverviewPage<ResultsPage<ModelQuote>>(
    'catalog',
    { ...params, group },
    active('pricing')
  )
  const performance = useOverviewPage<PerformanceChart>(
    'performance',
    { ...params, hours, kind, metric, group },
    active('performance')
  )
  const metricOptions = performanceMetrics(t, kind)
  const changes = useOverviewPage<ResultsPage<PriceChange>>(
    'changes',
    params,
    active('changes')
  )
  const queries = { groups, pricing, performance, changes } as const
  const meta = {
    groups: {
      label: t('Group Ratios'),
      description: t(
        'Standard multipliers for customer-selectable groups, without overrides.'
      ),
      placeholder: t('Search groups...'),
    },
    pricing: {
      label: t('Model Pricing'),
      description: t(
        'Platform selling prices at ×1, before any group multiplier.'
      ),
      placeholder: t('Search models'),
    },
    performance: {
      label: t('Model Performance'),
      description: t(
        'RPM is observed volume, not a limit. TPS is output generation speed. Relay metrics use completed aggregation buckets.'
      ),
      placeholder: t('Search models'),
    },
    changes: {
      label: t('Price Changes'),
      description: t(
        'Latest 50 changes to platform prices and standard group multipliers.'
      ),
      placeholder: t('Search'),
    },
  }
  const query = queries[tab]
  const result = {
    groups: groups.data?.page,
    pricing: pricing.data,
    performance: performance.data?.page,
    changes: changes.data,
  }[tab]
  const busy = query.isPending
  const displayCount = new Intl.NumberFormat(i18n.language)
  const date = new Intl.DateTimeFormat(i18n.language, {
    dateStyle: 'short',
    timeStyle: 'short',
  })

  function selectTab(next: OverviewTab, filter = '') {
    setSelectedModel(undefined)
    setTab(next)
    setGroup(filter)
    setSearch((current) => ({ value: '', revision: current.revision + 1 }))
    setPagination({ page: 1, keyword: '' })
  }

  return (
    <SectionPageLayout>
      <SectionPageLayout.Title>{t('Model Overview')}</SectionPageLayout.Title>
      <SectionPageLayout.Actions>
        <Button
          variant='outline'
          disabled={query.isFetching || pendingSearch}
          onClick={() => {
            void query.refetch()
            if (tab === 'changes') void refreshChanges()
          }}
        >
          <RefreshCw aria-hidden='true' data-icon='inline-start' />{' '}
          {t('Refresh')}
        </Button>
      </SectionPageLayout.Actions>
      <SectionPageLayout.Content>
        <p className='text-muted-foreground mb-2 text-sm'>
          {t(
            'Check group multipliers, then browse base prices and model performance.'
          )}
        </p>
        <Tabs
          value={tab}
          onValueChange={(value) => {
            if (typeof value === 'string' && Object.hasOwn(meta, value)) {
              selectTab(value as OverviewTab)
            }
          }}
          className='gap-4'
        >
          <TabsList
            variant='line'
            className='h-auto! w-full! flex-wrap justify-start! gap-1 border-b px-0 py-1'
          >
            <TabsTrigger
              value='groups'
              className='flex-none px-1.5 py-1.5 text-xs sm:px-2.5 sm:text-sm [&>svg]:hidden sm:[&>svg]:block'
            >
              <Layers aria-hidden='true' />
              {meta.groups.label}
            </TabsTrigger>
            <TabsTrigger
              ref={pricingTab}
              value='pricing'
              className='flex-none px-1.5 py-1.5 text-xs sm:px-2.5 sm:text-sm [&>svg]:hidden sm:[&>svg]:block'
            >
              <Tag aria-hidden='true' />
              {meta.pricing.label}
            </TabsTrigger>
            <TabsTrigger
              value='performance'
              className='flex-none px-1.5 py-1.5 text-xs sm:px-2.5 sm:text-sm [&>svg]:hidden sm:[&>svg]:block'
            >
              <Activity aria-hidden='true' />
              {meta.performance.label}
            </TabsTrigger>
            <TabsTrigger
              value='changes'
              className='flex-none px-1.5 py-1.5 text-xs sm:px-2.5 sm:text-sm [&>svg]:hidden sm:[&>svg]:block'
            >
              <History aria-hidden='true' />
              {meta.changes.label}
              {unread > 0 && <Badge variant='secondary'>{unread}</Badge>}
            </TabsTrigger>
          </TabsList>
          {(Object.keys(meta) as Array<keyof typeof meta>).map((name) => (
            <TabsContent key={name} value={name} className='space-y-4'>
              {tab === name && (
                <PageTransition className='space-y-4'>
                  {name === 'groups' && groups.data && (
                    <OverviewGroupSummary catalog={groups.data} />
                  )}
                  {name === 'performance' && (
                    <dl className='grid grid-cols-3 gap-2 rounded-xl border px-3 py-2.5 sm:px-4'>
                      {[
                        {
                          label: t('Quotable groups'),
                          value: performance.data?.group_count,
                        },
                        {
                          label: t('Catalog models'),
                          value: performance.data?.model_count,
                        },
                        {
                          label: t('Model samples matching filters'),
                          value: performance.data?.page.total,
                        },
                      ].map(({ label, value }) => (
                        <div
                          key={label}
                          className='min-w-0 px-1 sm:px-3 [&+div]:border-l'
                        >
                          <dt className='text-muted-foreground text-xs'>
                            {label}
                          </dt>
                          <dd className='mt-0.5 text-lg font-semibold tabular-nums'>
                            {value == null ? '—' : displayCount.format(value)}
                          </dd>
                        </div>
                      ))}
                    </dl>
                  )}
                  <section
                    className='overflow-hidden rounded-xl border'
                    aria-label={meta[name].label}
                    aria-busy={busy || pendingSearch || query.isPlaceholderData}
                  >
                    <div className='flex flex-wrap items-center justify-between gap-3 px-3 py-3 sm:px-4'>
                      <div className='min-w-0 flex-1 basis-64'>
                        <h3 className='text-sm font-semibold sm:text-base'>
                          {meta[name].label}
                        </h3>
                        <p className='text-muted-foreground mt-0.5 text-xs'>
                          {meta[name].description}
                        </p>
                      </div>
                      <div className='flex flex-wrap items-center gap-2'>
                        {(name === 'pricing' || name === 'performance') && (
                          <OverviewGroupPicker
                            value={group}
                            onChange={(next) => {
                              setGroup(next)
                              setPage(1)
                            }}
                          />
                        )}
                        {name === 'performance' && (
                          <>
                            <select
                              aria-label={t('Request type')}
                              className={overviewSelectClass}
                              value={kind}
                              onChange={(event) => {
                                setKind(event.target.value as PerformanceKind)
                                setMetric('requests')
                                setPage(1)
                              }}
                            >
                              <option value='relay'>
                                {t('Synchronous requests')}
                              </option>
                              <option value='tasks'>
                                {t('Asynchronous tasks')}
                              </option>
                            </select>
                            <select
                              aria-label={t('Chart metric')}
                              className={overviewSelectClass}
                              value={metric}
                              onChange={(event) => {
                                setMetric(
                                  event.target.value as PerformanceMetric
                                )
                                setPage(1)
                              }}
                            >
                              {Object.entries(metricOptions).map(
                                ([key, label]) => (
                                  <option key={key} value={key}>
                                    {label}
                                  </option>
                                )
                              )}
                            </select>
                            <select
                              aria-label={t('Statistical window')}
                              className={overviewSelectClass}
                              value={hours}
                              onChange={(event) => {
                                setHours(Number(event.target.value))
                                setPage(1)
                              }}
                            >
                              {[1, 6, 24].map((value) => (
                                <option key={value} value={value}>
                                  {t('Last {{hours}} hours', { hours: value })}
                                </option>
                              ))}
                            </select>
                          </>
                        )}
                        <div className='relative'>
                          {pendingSearch ? (
                            <LoaderCircle
                              aria-hidden='true'
                              className='text-muted-foreground pointer-events-none absolute top-1/2 left-2.5 size-3.5 -translate-y-1/2 motion-safe:animate-spin'
                            />
                          ) : (
                            <Search
                              aria-hidden='true'
                              className='text-muted-foreground pointer-events-none absolute top-1/2 left-2.5 size-3.5 -translate-y-1/2'
                            />
                          )}
                          <Input
                            type='search'
                            aria-label={meta[name].placeholder}
                            placeholder={meta[name].placeholder}
                            value={search.value}
                            onChange={(event) => {
                              setSearch({
                                ...search,
                                value: event.target.value,
                              })
                            }}
                            className='h-8 w-40 pl-8 sm:w-44'
                          />
                        </div>
                        {name === 'changes' && (
                          <Button
                            size='sm'
                            variant='outline'
                            onClick={markRead}
                            disabled={unread === 0}
                          >
                            {t('Mark all as read')}
                          </Button>
                        )}
                      </div>
                    </div>
                    {busy ? (
                      <div
                        className='space-y-3 border-t p-4'
                        role='status'
                        aria-label={t('Loading...')}
                      >
                        {name === 'performance' ? (
                          <Skeleton className='h-72 w-full' />
                        ) : (
                          [0, 1, 2].map((row) => (
                            <Skeleton key={row} className='h-9 w-full' />
                          ))
                        )}
                      </div>
                    ) : query.isError ? (
                      <div
                        role='alert'
                        className='flex flex-wrap items-center gap-3 border-t p-4'
                      >
                        <p className='text-destructive'>
                          {t('Unable to load model overview')}
                        </p>
                        <Button
                          size='sm'
                          variant='outline'
                          onClick={() => void query.refetch()}
                        >
                          {t('Retry')}
                        </Button>
                      </div>
                    ) : (
                      result && (
                        <>
                          {result.items.length === 0 ? (
                            <p className='text-muted-foreground border-t px-4 py-8 text-center'>
                              {t(
                                name === 'performance' &&
                                  performance.data?.available === false
                                  ? 'Performance collection is disabled'
                                  : name === 'performance'
                                    ? 'No samples match the selected filters.'
                                    : keyword
                                      ? 'No matching results'
                                      : 'No data'
                              )}
                            </p>
                          ) : (
                            <>
                              {name === 'groups' && groups.data && (
                                <OverviewGroupTable
                                  catalog={groups.data}
                                  onChoose={(groupName) => {
                                    selectTab('pricing', groupName)
                                    pricingTab.current?.focus()
                                  }}
                                />
                              )}
                              {name === 'pricing' && pricing.data && (
                                <OverviewPriceTable
                                  rows={pricing.data.items}
                                  selectedGroup={group}
                                  onDetails={(quote) => setDetails({ quote })}
                                />
                              )}
                              {name === 'performance' && performance.data && (
                                <div className='space-y-4 border-t px-3 py-4 sm:px-4'>
                                  <div className='text-muted-foreground flex flex-wrap justify-between gap-2 text-xs'>
                                    <span>
                                      {date.format(
                                        performance.data.start * 1000
                                      )}{' '}
                                      –{' '}
                                      {date.format(performance.data.end * 1000)}
                                    </span>
                                    <span>
                                      {t('Last updated: {{time}}', {
                                        time: date.format(
                                          performance.dataUpdatedAt
                                        ),
                                      })}
                                    </span>
                                  </div>
                                  <ModelPerformanceChart
                                    data={performance.data}
                                    kind={kind}
                                    metric={metric}
                                    onSelect={setSelectedModel}
                                  />
                                  {kind === 'tasks' && (
                                    <p className='text-muted-foreground text-xs'>
                                      {t(
                                        'Task success is based on finished tasks. Completion time is measured for successful tasks only.'
                                      )}
                                    </p>
                                  )}
                                </div>
                              )}
                              {name === 'changes' && changes.data && (
                                <OverviewChangesTable
                                  rows={changes.data.items}
                                  seen={seen}
                                  onDetails={(change) => setDetails({ change })}
                                />
                              )}
                            </>
                          )}
                          <OverviewPagination
                            result={result}
                            updating={pendingSearch || query.isPlaceholderData}
                            sizes={
                              name === 'performance' ? [8, 12, 20] : undefined
                            }
                            itemLabel={
                              name === 'performance' || name === 'pricing'
                                ? t('Models')
                                : undefined
                            }
                            onPage={setPage}
                            onPageSize={(size) => {
                              setPageSizes((current) => ({
                                ...current,
                                [tab]: size,
                              }))
                              setPage(1)
                            }}
                          />
                        </>
                      )
                    )}
                  </section>
                </PageTransition>
              )}
            </TabsContent>
          ))}
        </Tabs>
        <Sheet
          open={selectedModel != null}
          onOpenChange={(open) => {
            if (!open) setSelectedModel(undefined)
          }}
        >
          <SheetContent className='w-full overflow-y-auto sm:max-w-2xl'>
            {selectedModel && (
              <>
                <SheetHeader>
                  <SheetTitle className='break-all'>
                    {selectedModel.model_name}
                  </SheetTitle>
                  <SheetDescription>
                    {t(
                      kind === 'relay'
                        ? 'Synchronous requests'
                        : 'Asynchronous tasks'
                    )}{' '}
                    · {t('Last {{hours}} hours', { hours })}
                    {group && ' · ' + group}
                  </SheetDescription>
                </SheetHeader>
                <Suspense fallback={<Skeleton className='mx-4 h-52' />}>
                  <ModelPerformanceDetail
                    row={selectedModel}
                    kind={kind}
                    hours={hours}
                    group={group}
                    initialMetric={metric}
                  />
                </Suspense>
              </>
            )}
          </SheetContent>
        </Sheet>
        <Sheet
          open={details != null}
          onOpenChange={(open) => {
            if (!open) setDetails(undefined)
          }}
        >
          <SheetContent className='w-full overflow-y-auto sm:max-w-2xl'>
            <SheetHeader>
              <SheetTitle>
                {details &&
                  ('quote' in details
                    ? details.quote.model_name
                    : details.change.name)}
              </SheetTitle>
              <SheetDescription>
                {t(
                  details && 'change' in details
                    ? 'Price Changes'
                    : 'Base Price'
                )}
              </SheetDescription>
            </SheetHeader>
            <div className='space-y-4 px-4 pb-6'>
              {details &&
                ('quote' in details ? (
                  <>
                    <BasePrice
                      name={details.quote.model_name}
                      price={details.quote}
                    />
                    <section className='space-y-2'>
                      <h3 className='font-medium'>{t('Groups')}</h3>
                      <div className='flex flex-wrap gap-1.5'>
                        {details.quote.enable_groups.map((name) => (
                          <Badge
                            key={name}
                            variant='outline'
                            className='h-auto [overflow-wrap:anywhere] whitespace-normal'
                          >
                            {name}
                          </Badge>
                        ))}
                      </div>
                    </section>
                  </>
                ) : (
                  <>
                    <section>
                      <h3 className='mb-2 font-medium'>{t('Before')}</h3>
                      <ChangedPrice
                        name={details.change.name}
                        value={details.change.before}
                      />
                    </section>
                    <section>
                      <h3 className='mb-2 font-medium'>{t('After')}</h3>
                      <ChangedPrice
                        name={details.change.name}
                        value={details.change.after}
                      />
                    </section>
                  </>
                ))}
            </div>
          </SheetContent>
        </Sheet>
      </SectionPageLayout.Content>
    </SectionPageLayout>
  )
}
