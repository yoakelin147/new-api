import { buildWorkbook, type Workbook } from './workbook'

export async function generateWorkbook(job: Workbook): Promise<Uint8Array> {
  if (job.rows.length <= 500 || typeof Worker === 'undefined')
    return buildWorkbook(job)
  let worker: Worker | undefined
  try {
    const task = new Worker(new URL('./workbook.worker.ts', import.meta.url), {
      type: 'module',
    })
    worker = task
    return await new Promise<Uint8Array>((resolve, reject) => {
      task.onmessage = (event: MessageEvent<Uint8Array>) => resolve(event.data)
      task.onmessageerror = reject
      task.onerror = reject
      task.postMessage(job)
    })
  } catch {
    // A restrictive CSP may block creation of workers. Keep the download available.
    return buildWorkbook(job)
  } finally {
    worker?.terminate()
  }
}
