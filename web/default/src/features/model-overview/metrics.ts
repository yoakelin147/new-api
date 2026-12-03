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
import type { TFunction } from 'i18next'
import type { PerformanceKind, PerformanceMetric } from './api'

export function performanceMetrics(t: TFunction, kind: PerformanceKind) {
  return {
    requests: t(kind === 'relay' ? 'Request Count' : 'Accepted tasks'),
    rpm: t(kind === 'relay' ? 'Average RPM' : 'Task RPM'),
    success_rate: t(kind === 'relay' ? 'Success rate' : 'Task success rate'),
    latency_ms: t(
      kind === 'relay' ? 'Average latency' : 'Average video completion time'
    ),
    ...(kind === 'relay' && { tps: t('Output TPS'), ttft_ms: t('TTFT') }),
  }
}

export function displayPerformance(
  value: number | null,
  metric: PerformanceMetric,
  locale: string
) {
  if (value == null) return '—'
  const number = new Intl.NumberFormat(locale, {
    maximumFractionDigits: metric === 'requests' ? 0 : 3,
  })
  if (metric === 'latency_ms') return `${number.format(value / 1000)} s`
  return (
    number.format(value) +
    (metric === 'success_rate' ? '%' : metric === 'ttft_ms' ? ' ms' : '')
  )
}
