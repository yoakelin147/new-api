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
import assert from 'node:assert/strict'
import { describe, test } from 'node:test'
import {
  transformFormDataToPayload,
  transformUserToFormDefaults,
  USER_FORM_DEFAULT_VALUES,
  userFormSchema,
  type UserFormValues,
} from './user-form.ts'

describe('user creation email', () => {
  test('validates and includes an optional email only when creating a user', () => {
    const values = {
      username: 'customer',
      display_name: 'Customer',
      password: 'password123',
      role: 1,
      email: ' customer@example.com ',
    } as UserFormValues

    const parsed = userFormSchema.parse(values)
    assert.equal(parsed.email, 'customer@example.com')
    assert.equal(
      transformFormDataToPayload(parsed).email,
      'customer@example.com'
    )
    assert.equal(transformFormDataToPayload(parsed, 10).email, undefined)
    assert.equal(
      userFormSchema.safeParse({ ...values, email: 'not-an-email' }).success,
      false
    )
    assert.equal(userFormSchema.parse({ ...values, email: '   ' }).email, '')
  })
})

test('customer sales selection supports create, edit, clear and role changes', () => {
  const values = { ...USER_FORM_DEFAULT_VALUES, sales_user_ids: [1, 2] }
  assert.deepEqual(transformFormDataToPayload(values).sales_user_ids, [1, 2])
  assert.deepEqual(
    transformFormDataToPayload(values, 10).sales_user_ids,
    [1, 2]
  )
  assert.deepEqual(
    transformFormDataToPayload({ ...values, sales_user_ids: [] }, 10)
      .sales_user_ids,
    []
  )
  for (const role of [5, 10, 100]) {
    assert.equal(
      transformFormDataToPayload({ ...values, role }, 10).sales_user_ids,
      undefined
    )
  }
  const customer = {
    id: 10,
    username: 'customer',
    display_name: '',
    role: 1,
    status: 1,
    quota: 0,
    used_quota: 0,
    request_count: 0,
    group: 'default',
    sales_user_ids: [2],
  }
  assert.deepEqual(transformUserToFormDefaults(customer).sales_user_ids, [2])
  assert.deepEqual(
    transformUserToFormDefaults({ ...customer, sales_user_ids: undefined })
      .sales_user_ids,
    []
  )
})
