export type XlsxCell = string | number | null
const integerFormat = new Intl.NumberFormat('en-US')

export function getColumnWidth(rows: XlsxCell[][], index: number) {
  const maxLength = rows.reduce((max, row) => {
    const value = row[index]
    let text = String(value ?? '')
    if (typeof value === 'number') {
      text = Number.isInteger(value)
        ? integerFormat.format(value)
        : value.toFixed(6)
    }
    const width = Array.from(text).reduce(
      (length, character) => length + (character.charCodeAt(0) > 255 ? 2 : 1),
      0
    )
    return Math.max(max, width)
  }, 8)
  return Math.min(Math.max(maxLength + 3, 16), 54)
}

export function getCellStyle(
  rowIndex: number,
  columnIndex: number,
  value: XlsxCell,
  headers: readonly XlsxCell[]
) {
  if (rowIndex === 0) return 1
  if (typeof value !== 'number') return 2
  const header = String(headers[columnIndex] || '')
  if (
    header === '请求数' ||
    header === '代理商 ID' ||
    header === '视频结算任务数' ||
    header.endsWith('Token') ||
    header === '输入 Token（不含缓存）'
  )
    return 3
  return 4
}
