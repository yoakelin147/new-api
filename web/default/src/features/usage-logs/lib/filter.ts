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
/**
 * Utility functions for usage logs filters
 */
import { LOG_CATEGORY_LABELS } from '../constants'
import type {
  LogCategory,
  LogFilters,
  CommonLogFilters,
  DrawingLogFilters,
  TaskLogFilters,
} from '../types'

// ============================================================================
// Filter Building Functions
// ============================================================================

/**
 * Build search params from filters based on log category
 */
export function buildSearchParams(
  filters: LogFilters,
  logCategory: LogCategory
): Record<string, unknown> {
  const result: Record<string, unknown> = {}
  if (filters.startTime) result.startTime = filters.startTime.getTime()
  if (filters.endTime) result.endTime = filters.endTime.getTime()
  const add = (field: string, value?: string) => {
    const text = value?.trim()
    if (text) result[field] = text
  }
  add('channel', filters.channel)
  if (logCategory === 'common') {
    const common = filters as CommonLogFilters
    for (const key of [
      'model',
      'token',
      'group',
      'username',
      'requestId',
      'upstreamRequestId',
    ] as const)
      add(key, common[key])
  } else if (logCategory === 'drawing')
    add('filter', (filters as DrawingLogFilters).mjId)
  else if (logCategory === 'task')
    add('filter', (filters as TaskLogFilters).taskId)
  return result
}

/**
 * Get log category display name
 */
export function getLogCategoryLabel(category: LogCategory): string {
  return LOG_CATEGORY_LABELS[category]
}
