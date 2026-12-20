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
import { z } from 'zod'
import {
  formatQuotaWithCurrency,
  getCurrencyFractionDigits,
} from '@/lib/currency'
import { quotaUnitsToDollars } from '@/lib/format'
import { DEFAULT_GROUP, USER_ROLE } from '../constants'
import { type UserFormData, type User } from '../types'

// ============================================================================
// Form Schema
// ============================================================================

export const userFormSchema = z.object({
  username: z.string().min(1, 'Username is required'),
  display_name: z.string().optional(),
  email: z
    .string()
    .trim()
    .max(50)
    .refine((value) => value === '' || z.email().safeParse(value).success, {
      message: 'Please enter a valid email address',
    })
    .optional(),
  password: z.string().optional(),
  role: z.number().optional(),
  group: z.string().optional(),
  remark: z.string().optional(),
  sales_user_ids: z.array(z.number().int().positive()).optional(),
})

export type UserFormValues = z.infer<typeof userFormSchema>

// ============================================================================
// Form Defaults
// ============================================================================

export const USER_FORM_DEFAULT_VALUES: UserFormValues = {
  username: '',
  display_name: '',
  email: '',
  password: '',
  role: 1, // Default to common user
  group: DEFAULT_GROUP,
  remark: '',
  sales_user_ids: [],
}

// ============================================================================
// Form Data Transformation
// ============================================================================

/**
 * Transform form data to API payload
 */
export function transformFormDataToPayload(
  data: UserFormValues,
  userId?: number
): UserFormData & { id?: number } {
  const payload: UserFormData & { id?: number } = {
    username: data.username,
    display_name: data.display_name || data.username,
  }
  if (
    (data.role ?? USER_ROLE.USER) === USER_ROLE.USER ||
    data.role === USER_ROLE.AGENT
  ) {
    payload.sales_user_ids = data.sales_user_ids ?? []
  }

  // For create: only send required fields
  if (userId === undefined) {
    payload.password = data.password || undefined
    payload.role = data.role || 1 // Default to common user
    payload.email = data.email || undefined
    if (data.role === USER_ROLE.AGENT) payload.group = data.group
  } else {
    // For update: quota is adjusted atomically via /api/user/manage, not sent here
    payload.role = data.role
    payload.group = data.group
    payload.remark = data.remark || undefined
    payload.id = userId
  }

  return payload
}

/**
 * Transform user data to form defaults
 */
export function transformUserToFormDefaults(user: User): UserFormValues {
  return {
    username: user.username,
    display_name: user.display_name,
    email: user.email || '',
    password: '',
    role: user.role,
    group: user.group || DEFAULT_GROUP,
    remark: user.remark || '',
    sales_user_ids: user.sales_user_ids ?? [],
  }
}

/** Match wallet precision without abbreviating tokens or inflating tiny balances. */
export function formatUserQuota(quota: number): string {
  const amount = Math.abs(quotaUnitsToDollars(quota))
  const digits = getCurrencyFractionDigits(amount)
  return formatQuotaWithCurrency(quota, {
    abbreviate: false,
    digitsSmall: amount > 0 && amount < 10 ** -digits ? 8 : digits,
  })
}
