import {
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  type RefObject,
} from 'react'
import {
  ArrowDown,
  ArrowUp,
  ArrowUpDown,
  GitMerge,
  Pencil,
  Plus,
  Search,
  Trash2,
  X,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { cn } from '@/lib/utils'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Empty, EmptyHeader, EmptyTitle } from '@/components/ui/empty'
import {
  InputGroup,
  InputGroupAddon,
  InputGroupButton,
  InputGroupInput,
} from '@/components/ui/input-group'
import { Skeleton } from '@/components/ui/skeleton'
import { StaticDataTable } from '@/components/data-table/static/static-data-table'
import { OverviewPagination } from '@/features/model-overview/pagination'
import { filterRatioRules, formatRatio, type RatioOrder } from './ratio-rules'
import type { ChannelProfitRatio } from './types'

export function RatioRulesTable({
  searchRef,
  ...props
}: {
  rows: ChannelProfitRatio[]
  loading: boolean
  failed: boolean
  busy: boolean
  editingId?: number
  searchRef: RefObject<HTMLInputElement | null>
  onRetry: () => void
  onAdd: () => void
  onEdit: (row: ChannelProfitRatio) => void
  onDelete: (source: ChannelProfitRatio) => void
  onMerge: (source: ChannelProfitRatio) => void
}) {
  const { t } = useTranslation()
  const [search, setSearch] = useState('')
  const [order, setOrder] = useState<RatioOrder>('default')
  const [page, setPage] = useState(1)
  const [size, setSize] = useState(10)
  const table = useRef<HTMLDivElement>(null)
  const query = search.trim()
  const [legacyOnly, setLegacyOnly] = useState(false)
  const legacy = useMemo(
    () => props.rows.filter((row) => row.group),
    [props.rows]
  )
  const showLegacy = legacyOnly && legacy.length > 0
  const scope = showLegacy ? legacy : props.rows
  const filtered = useMemo(
    () => filterRatioRules(scope, query, order),
    [scope, query, order]
  )
  const current = Math.min(page, Math.max(1, Math.ceil(filtered.length / size)))
  const items = filtered.slice((current - 1) * size, current * size)
  const searchLabel = t('Search by channel ID, name, model, ratio or remark')
  const SortIcon =
    order === 'default' ? ArrowUpDown : order === 'asc' ? ArrowUp : ArrowDown
  const sortLabel =
    order === 'default'
      ? t('Lowest ratio first')
      : order === 'asc'
        ? t('Highest ratio first')
        : t('Sort by ID')
  const changeSearch = (value: string) => {
    setSearch(value)
    setPage(1)
  }
  useLayoutEffect(() => {
    table.current?.scrollTo(0, 0)
  }, [current, size, order, query, showLegacy])

  return (
    <div className='flex h-full min-h-0 min-w-0 flex-col gap-3'>
      <div className='flex shrink-0 items-center gap-2'>
        <InputGroup>
          <InputGroupAddon>
            <Search aria-hidden='true' />
          </InputGroupAddon>
          <InputGroupInput
            ref={searchRef}
            aria-label={searchLabel}
            placeholder={searchLabel}
            autoComplete='off'
            value={search}
            onChange={(event) => changeSearch(event.target.value)}
          />
          {search && (
            <InputGroupAddon align='inline-end'>
              <InputGroupButton
                size='icon-xs'
                aria-label={t('Clear search')}
                onClick={() => {
                  changeSearch('')
                  searchRef.current?.focus()
                }}
              >
                <X aria-hidden='true' />
              </InputGroupButton>
            </InputGroupAddon>
          )}
        </InputGroup>
        <Button
          type='button'
          variant='outline'
          className='lg:hidden'
          onClick={props.onAdd}
        >
          <Plus data-icon='inline-start' />
          {t('Add Rule')}
        </Button>
      </div>
      {legacy.length > 0 && (
        <div className='flex shrink-0 items-center gap-2'>
          <Button
            type='button'
            size='sm'
            variant={showLegacy ? 'default' : 'outline'}
            aria-pressed={showLegacy}
            onClick={() => {
              setLegacyOnly(!showLegacy)
              setPage(1)
            }}
          >
            {t('Legacy rules')} · {legacy.length}
          </Button>
          <span className='text-muted-foreground text-xs'>
            {t(
              'Legacy rules still match their original groups until merged or deleted.'
            )}
          </span>
        </div>
      )}
      <div className='flex min-h-0 flex-1 flex-col overflow-hidden rounded-xl border'>
        {props.loading ? (
          <div className='grid gap-2 p-3'>
            {Array.from({ length: 6 }, (_, index) => (
              <Skeleton key={index} className='h-9' />
            ))}
          </div>
        ) : props.failed ? (
          <Empty>
            <EmptyHeader>
              <EmptyTitle>{t('Failed to load data')}</EmptyTitle>
            </EmptyHeader>
            <Button type='button' variant='outline' onClick={props.onRetry}>
              {t('Retry')}
            </Button>
          </Empty>
        ) : (
          <>
            <StaticDataTable
              className='min-h-0 flex-1 [scrollbar-gutter:stable] overflow-auto rounded-none border-0 [&>[data-slot=table-container]]:overflow-visible'
              containerProps={{ ref: table }}
              tableClassName='table-fixed [&_thead]:bg-muted [&_thead]:sticky [&_thead]:top-0 [&_thead]:z-10'
              data={items}
              getRowKey={(row) => row.id}
              getRowClassName={(row) =>
                cn(row.id === props.editingId && 'bg-accent')
              }
              columns={[
                {
                  id: 'channel',
                  header: t('Channel'),
                  cell: (row) => (
                    <div className='flex min-w-0 flex-col gap-0.5'>
                      <span
                        className='font-medium break-all whitespace-normal sm:truncate'
                        title={`#${row.channel_id} ${row.channel_name}`}
                      >
                        <span className='text-muted-foreground'>
                          #{row.channel_id}
                        </span>{' '}
                        {row.channel_name}
                      </span>
                      <span className='text-muted-foreground text-xs break-all whitespace-normal sm:hidden'>
                        {row.model_name || t('Channel default')}
                      </span>
                      {row.group && (
                        <div className='flex flex-wrap items-center gap-1 break-all whitespace-normal'>
                          <Badge variant='secondary'>{t('Legacy rule')}</Badge>
                          <span>{row.group}</span>
                        </div>
                      )}
                      {row.remark && (
                        <span
                          className='text-muted-foreground text-xs break-all whitespace-normal sm:truncate'
                          title={row.remark}
                        >
                          {row.remark}
                        </span>
                      )}
                    </div>
                  ),
                },
                {
                  id: 'model',
                  header: t('Model'),
                  className: 'hidden w-[30%] sm:table-cell',
                  cellClassName: 'hidden sm:table-cell',
                  cell: (row) => row.model_name || t('Channel default'),
                },
                {
                  id: 'ratio',
                  header: (
                    <Button
                      type='button'
                      size='sm'
                      variant='ghost'
                      className='max-w-full'
                      title={sortLabel}
                      aria-label={`${t('Upstream Ratio')} · ${sortLabel}`}
                      onClick={() => {
                        setOrder(
                          order === 'default'
                            ? 'asc'
                            : order === 'asc'
                              ? 'desc'
                              : 'default'
                        )
                        setPage(1)
                      }}
                    >
                      <span className='truncate'>{t('Upstream Ratio')}</span>
                      <SortIcon data-icon='inline-end' />
                    </Button>
                  ),
                  className: 'w-24 px-0 text-right sm:w-32',
                  cellClassName: 'text-right tabular-nums',
                  cell: (row) => (
                    <div className='flex flex-col items-end gap-1'>
                      <span className='font-semibold break-all whitespace-normal'>
                        {formatRatio(row.upstream_ratio)}
                      </span>
                      {!row.enabled && (
                        <Badge variant='outline'>{t('Disabled')}</Badge>
                      )}
                    </div>
                  ),
                },
                {
                  id: 'action',
                  header: t('Operation'),
                  className: 'w-20 text-right sm:w-32',
                  cell: (row) => (
                    <div className='flex justify-end gap-1'>
                      <Button
                        type='button'
                        variant='ghost'
                        size='icon-sm'
                        disabled={props.busy}
                        onClick={() =>
                          row.group ? props.onMerge(row) : props.onEdit(row)
                        }
                        aria-label={row.group ? t('Merge rule') : t('Edit')}
                        title={row.group ? t('Merge rule') : t('Edit')}
                      >
                        {row.group ? <GitMerge /> : <Pencil />}
                      </Button>
                      <Button
                        type='button'
                        variant='ghost'
                        size='icon-sm'
                        disabled={props.busy}
                        onClick={() => props.onDelete(row)}
                        aria-label={t('Delete')}
                        title={t('Delete')}
                      >
                        <Trash2 />
                      </Button>
                    </div>
                  ),
                },
              ]}
              emptyContent={
                <Empty>
                  <EmptyHeader>
                    <EmptyTitle>
                      {query
                        ? t('No matching rules')
                        : t('No upstream ratio settings')}
                    </EmptyTitle>
                  </EmptyHeader>
                </Empty>
              }
            />
            <OverviewPagination
              result={{
                items,
                page: current,
                page_size: size,
                total: filtered.length,
              }}
              updating={false}
              sizes={[10, 20, 50, 100]}
              onPage={setPage}
              onPageSize={(next) => {
                setSize(next)
                setPage(1)
              }}
            />
          </>
        )}
      </div>
    </div>
  )
}
