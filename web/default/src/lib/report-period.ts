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
import { dateToUnixTimestamp, getStartOfDay } from './time'

export const PERIOD_OPTIONS = [
  { value: 'today', label: 'Today' },
  { value: 'yesterday', label: 'Yesterday' },
  { value: 'week', label: 'This Week Range' },
  { value: 'month', label: 'This Month Range' },
  { value: 'last_month', label: 'Last Month Range' },
] as const

export type ReportPeriod = (typeof PERIOD_OPTIONS)[number]['value'] | 'custom'

export function yesterdayRange(now = new Date()) {
  const today = getStartOfDay(now)
  const start = new Date(today)
  start.setDate(today.getDate() - 1)
  return { start, end: new Date(today.getTime() - 1) }
}

export function getPeriodRange(period: ReportPeriod, now = new Date()) {
  if (period === 'yesterday') {
    const { start, end } = yesterdayRange(now)
    return { start: dateToUnixTimestamp(start), end: dateToUnixTimestamp(end) }
  }
  const start = getStartOfDay(now)
  let end = now
  if (period === 'week') start.setDate(now.getDate() - ((now.getDay() + 6) % 7))
  else if (period === 'month') start.setDate(1)
  else if (period === 'last_month') {
    start.setDate(1)
    start.setMonth(now.getMonth() - 1)
    end = new Date(now.getFullYear(), now.getMonth(), 1, 0, 0, 0, -1)
  }
  return { start: dateToUnixTimestamp(start), end: dateToUnixTimestamp(end) }
}

export function getFilterRange(filters: {
  period: ReportPeriod
  start_timestamp?: number
  end_timestamp?: number
}) {
  if (
    filters.period === 'custom' &&
    filters.start_timestamp &&
    filters.end_timestamp
  ) {
    return {
      start: filters.start_timestamp,
      end: filters.end_timestamp,
    }
  }
  return getPeriodRange(filters.period)
}
