import { useRef, useState } from 'react'
import {
  ChevronLeft,
  ChevronRight,
  Clock3,
  Download,
  FileSpreadsheet,
  Loader2,
  Trash2,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { useAuthStore } from '@/stores/auth-store'
import { formatTimestampToDate } from '@/lib/format'
import { Button } from '@/components/ui/button'
import {
  Popover,
  PopoverContent,
  PopoverDescription,
  PopoverTitle,
  PopoverTrigger,
} from '@/components/ui/popover'
import {
  updateHistory,
  recordSchema,
  type Change,
  type ExportFile,
  type ExportRecord,
  type HistoryModule,
} from './storage'

const pageSize = 10

type Actions = {
  module: HistoryModule
  disabled?: boolean
  generate: (record?: ExportRecord) => Promise<ExportFile | null>
}

function filename(item: Pick<ExportRecord, 'kind' | 'createdAt'>) {
  const date = new Date(item.createdAt)
  const pad = (v: number) => String(v).padStart(2, '0')
  return `${item.kind}_${date.getFullYear()}${pad(date.getMonth() + 1)}${pad(date.getDate())}_${pad(date.getHours())}${pad(date.getMinutes())}${pad(date.getSeconds())}.xlsx`
}

function download(record: ExportRecord, content: Uint8Array) {
  const buffer =
    content.buffer instanceof ArrayBuffer &&
    content.byteLength === content.buffer.byteLength
      ? content.buffer
      : new Uint8Array(content).buffer
  const url = URL.createObjectURL(
    new Blob([buffer], {
      type: 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet',
    })
  )
  const link = document.createElement('a')
  link.href = url
  link.download = filename(record)
  document.body.appendChild(link)
  try {
    link.click()
  } finally {
    link.remove()
    setTimeout(() => URL.revokeObjectURL(url), 1000)
  }
}

export function ExportActions(props: Actions) {
  const owner = useAuthStore((state) =>
    state.auth.user ? `${state.auth.user.id}:${state.auth.user.role}` : ''
  )
  if (!owner) return null
  return (
    <AccountExports key={`${owner}:${props.module}`} {...props} owner={owner} />
  )
}

function AccountExports(props: Actions & { owner: string }) {
  const { t } = useTranslation()
  const [open, setOpen] = useState(false)
  const [busy, setBusy] = useState('')
  const running = useRef(false)
  const [records, setRecords] = useState<ExportRecord[]>([])
  const [temporary, setTemporary] = useState(false)
  const [page, setPage] = useState(1)
  const [loading, setLoading] = useState(false)
  const revision = useRef(0)
  const pages = Math.max(1, Math.ceil(records.length / pageSize))
  const current = Math.min(page, pages)
  const warning = t(
    'Browser storage unavailable. Changes to export history last only until reload.'
  )
  async function refresh(change?: Change) {
    const version = ++revision.current
    setLoading(true)
    try {
      const result = await updateHistory(props.owner, change)
      if (version !== revision.current) return
      setRecords(
        result.records.filter((record) => record.module === props.module)
      )
      setTemporary(result.temporary)
      if (result.temporary && change)
        toast.warning(warning, { id: 'export-storage' })
    } finally {
      if (version === revision.current) setLoading(false)
    }
  }
  async function run(previous?: ExportRecord) {
    if (running.current) return
    running.current = true
    setBusy(previous?.id ?? 'new')
    try {
      const file = await props.generate(previous)
      const actor = useAuthStore.getState().auth.user
      let uid: string | null = null
      try {
        uid = window.localStorage.getItem('uid')
      } catch {
        /* Storage can be denied; use the active application account. */
      }
      if (
        !actor ||
        `${actor.id}:${actor.role}` !== props.owner ||
        (uid != null && uid !== String(actor.id))
      )
        return
      if (!file) {
        toast.warning(t('No data to export'))
        return
      }
      const { content, ...metadata } = file
      const createdAt = Date.now()
      const record: ExportRecord = {
        ...metadata,
        id: `${createdAt}-${Math.random().toString(36).slice(2)}`,
        createdAt,
        module: props.module,
        size: content.byteLength,
      }
      download(record, content)
      toast.success(t('Export completed'))
      setPage(1)
      const safe = recordSchema.safeParse(record)
      if (safe.success) await refresh({ add: safe.data })
      else
        toast.warning(
          t('File generated but the history entry could not be saved.')
        )
    } catch {
      toast.error(
        previous
          ? t('Unable to re-export. Check your access or run a new search.')
          : t('Export failed')
      )
    } finally {
      running.current = false
      setBusy('')
    }
  }
  return (
    <>
      <Button
        type='button'
        variant='outline'
        size='sm'
        className='rounded-full'
        disabled={!!busy || props.disabled}
        onClick={() => void run()}
      >
        {busy === 'new' ? (
          <Loader2 className='animate-spin' />
        ) : (
          <Download data-icon='inline-start' />
        )}
        {t('Export XLSX')}
      </Button>
      <Popover
        open={open}
        onOpenChange={(next) => {
          setOpen(next)
          if (next) {
            setPage(1)
            void refresh()
          }
        }}
      >
        <PopoverTrigger
          render={
            <Button
              type='button'
              variant='outline'
              size='sm'
              className='rounded-full'
            />
          }
        >
          <Clock3 data-icon='inline-start' />
          {t('Export Records')}
        </PopoverTrigger>
        <PopoverContent
          align='end'
          className='max-h-[min(540px,var(--available-height),80dvh)] w-[min(460px,calc(100vw-2rem))] gap-0 overflow-y-auto p-0'
        >
          <div className='grid gap-1.5 border-b px-4 py-3'>
            <div className='flex items-center justify-between gap-2'>
              <PopoverTitle>{t('Export Records')}</PopoverTitle>
              {records.length > 0 && (
                <Button
                  size='sm'
                  variant='ghost'
                  disabled={!!busy || loading}
                  onClick={() => void refresh({ clear: props.module })}
                >
                  <Trash2 />
                  {t('Clear all')}
                </Button>
              )}
            </div>
            <PopoverDescription className='text-xs'>
              {temporary
                ? warning
                : t(
                    'This browser only. Up to 50 records per account for 30 days.'
                  )}
            </PopoverDescription>
            <p className='text-muted-foreground text-xs'>
              {t(
                'Re-export uses the original filters and the data you can access now.'
              )}
            </p>
          </div>
          {loading && records.length === 0 && (
            <p role='status' className='p-5 text-center'>
              {t('Loading...')}
            </p>
          )}
          {!loading && records.length === 0 && (
            <div className='text-muted-foreground flex min-h-28 flex-col items-center justify-center gap-2'>
              <Clock3 className='size-7' />
              {t('No export records')}
            </div>
          )}
          {records.length > 0 && (
            <div
              className='min-h-0 divide-y overflow-y-auto px-3'
              aria-busy={loading}
              key={current}
            >
              {records
                .slice((current - 1) * pageSize, current * pageSize)
                .map((record) => (
                  <div className='flex items-center gap-2 py-3' key={record.id}>
                    <FileSpreadsheet
                      className='text-success hidden size-5 shrink-0 sm:block'
                      aria-hidden='true'
                    />
                    <div className='grid min-w-0 flex-1 gap-1'>
                      <span
                        className='truncate text-sm font-medium'
                        title={filename(record)}
                      >
                        {filename(record)}
                      </span>
                      <span className='text-muted-foreground text-xs'>
                        {formatTimestampToDate(
                          Math.floor(record.createdAt / 1000)
                        )}{' '}
                        ·{' '}
                        {t('{{rows}} rows', {
                          rows: record.rowCount.toLocaleString(),
                        })}{' '}
                        · {Math.max(1, Math.round(record.size / 1024))} KB
                      </span>
                      {record.start && record.end && (
                        <span className='text-muted-foreground text-xs'>
                          {record.granularity && (
                            <>
                              {record.granularity === 'day'
                                ? t('Daily Query')
                                : t('Monthly Query')}{' '}
                              ·{' '}
                            </>
                          )}
                          {formatTimestampToDate(record.start).slice(0, 16)} ~{' '}
                          {formatTimestampToDate(record.end).slice(0, 16)}
                        </span>
                      )}
                    </div>
                    {record.receipt ? (
                      <Button
                        variant='outline'
                        size='sm'
                        disabled={!!busy || loading}
                        onClick={() => void run(record)}
                      >
                        {busy === record.id && (
                          <Loader2 className='animate-spin' />
                        )}
                        {t('Re-export')}
                      </Button>
                    ) : (
                      <span className='text-muted-foreground text-xs'>
                        {t('Run a new search')}
                      </span>
                    )}
                    <Button
                      variant='ghost'
                      size='icon-sm'
                      aria-label={t('Delete')}
                      disabled={!!busy || loading}
                      onClick={() =>
                        void refresh({
                          remove: record.id,
                          module: props.module,
                        })
                      }
                    >
                      <Trash2 />
                    </Button>
                  </div>
                ))}
            </div>
          )}
          {pages > 1 && (
            <div className='flex items-center justify-end gap-2 border-t px-4 py-2 text-xs'>
              {t('Page {{current}} of {{total}}', { current, total: pages })}
              <Button
                variant='outline'
                size='icon-sm'
                aria-label={t('Previous')}
                disabled={current <= 1}
                onClick={() => setPage(current - 1)}
              >
                <ChevronLeft />
              </Button>
              <Button
                variant='outline'
                size='icon-sm'
                aria-label={t('Next')}
                disabled={current >= pages}
                onClick={() => setPage(current + 1)}
              >
                <ChevronRight />
              </Button>
            </div>
          )}
        </PopoverContent>
      </Popover>
    </>
  )
}
