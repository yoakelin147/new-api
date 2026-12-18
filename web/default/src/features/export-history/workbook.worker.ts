import { buildWorkbook, type Workbook } from './workbook'

self.onmessage = (event: MessageEvent<Workbook>) => {
  const content = buildWorkbook(event.data)
  self.postMessage(content, { transfer: [content.buffer] })
}
