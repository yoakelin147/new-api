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
import { BriefcaseBusiness, Building2 } from 'lucide-react'
import assert from 'node:assert/strict'
import { afterEach, describe, test } from 'node:test'
import {
  DEFAULT_CURRENCY_CONFIG,
  useSystemConfigStore,
  type CurrencyConfig,
} from '@/stores/system-config-store'
import { formatQuota, parseQuotaFromDollars } from '@/lib/format'
import { getUserRoleOptions, USER_ROLE, USER_ROLES } from '../constants'
import {
  formatUserQuota,
  transformFormDataToPayload,
  transformUserToFormDefaults,
  USER_FORM_DEFAULT_VALUES,
  userFormSchema,
  type UserFormValues,
} from './user-form.ts'

describe('read-only user balance', () => {
  const original = useSystemConfigStore.getState().config
  function setCurrency(currency: Partial<CurrencyConfig>) {
    useSystemConfigStore.setState({
      config: {
        ...original,
        currency: { ...DEFAULT_CURRENCY_CONFIG, ...currency },
      },
    })
  }

  afterEach(() => useSystemConfigStore.setState({ config: original }))

  test('shows the wallet amount on either side of a rounded CNY conversion', () => {
    for (const [rate, quota] of [
      [7, 357143],
      [7.2, 347222],
    ] as const) {
      setCurrency({ quotaDisplayType: 'CNY', usdExchangeRate: rate })
      assert.equal(parseQuotaFromDollars(5), quota)
      assert.equal(formatUserQuota(quota), '¥5')
      assert.equal(formatUserQuota(-quota), formatQuota(-quota))
      assert.equal(formatUserQuota(parseQuotaFromDollars(0.5)), '¥0.5')
    }
  })

  test('preserves small and negative amounts and shows full token counts', () => {
    setCurrency({ quotaDisplayType: 'USD', usdExchangeRate: 7 })
    assert.equal(formatUserQuota(0), '$0')
    assert.equal(formatUserQuota(1), '$0.000002')
    assert.equal(formatUserQuota(-1), '-$0.000002')
    assert.equal(formatUserQuota(617000), '$1.23')
    setCurrency({
      quotaDisplayType: 'CUSTOM',
      customCurrencySymbol: '€',
      customCurrencyExchangeRate: 2.5,
      quotaPerUnit: 100000,
    })
    assert.equal(formatUserQuota(200000), '€ 5')
    setCurrency({ quotaDisplayType: 'TOKENS' })
    assert.equal(formatUserQuota(2147483647), '2147483647')
  })

  test('a negative balance cannot block or be written back by profile edits', () => {
    const defaults = transformUserToFormDefaults({
      id: 10,
      username: 'customer',
      display_name: 'Customer',
      role: 1,
      status: 1,
      quota: -357143,
      used_quota: 600000,
      request_count: 1,
      group: 'default',
    })
    assert.ok(!('quota_dollars' in defaults))
    const edit = userFormSchema.parse({
      ...defaults,
      group: 'plus',
      remark: 'Updated',
    })
    assert.deepEqual(transformFormDataToPayload(edit, 10), {
      id: 10,
      username: 'customer',
      display_name: 'Customer',
      role: 1,
      sales_user_ids: [],
      group: 'plus',
      remark: 'Updated',
    })
  })
})

test('role filters and rows distinguish resellers from sales', () => {
  const options = getUserRoleOptions((key) => key)
  for (const [role, icon] of [
    [USER_ROLE.AGENT, Building2],
    [USER_ROLE.SALES, BriefcaseBusiness],
  ] as const) {
    assert.equal(USER_ROLES[role].icon, icon)
    assert.equal(
      options.find((option) => option.value === String(role))?.icon,
      icon
    )
  }
})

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
    assert.equal(transformFormDataToPayload(parsed).password, values.password)
    assert.ok(!('password' in transformFormDataToPayload(parsed, 10)))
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
  const inherited = transformUserToFormDefaults({
    ...customer,
    agent_id: 5,
    inherited_sales_user_ids: [1, 3],
  })
  assert.deepEqual(
    transformFormDataToPayload(inherited, customer.id).sales_user_ids,
    [2]
  )
  assert.deepEqual(
    transformUserToFormDefaults({ ...customer, sales_user_ids: undefined })
      .sales_user_ids,
    []
  )
})

test('reseller creation and editing preserve the platform group and sales assignments', () => {
  const form = {
    ...USER_FORM_DEFAULT_VALUES,
    role: 6,
    group: 'codex',
    sales_user_ids: [2],
  }
  for (const id of [undefined, 10]) {
    const payload = transformFormDataToPayload(form, id)
    assert.equal(payload.group, 'codex')
    assert.deepEqual(payload.sales_user_ids, [2])
  }
})
