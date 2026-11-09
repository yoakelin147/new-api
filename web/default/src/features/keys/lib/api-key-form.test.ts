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
import { test } from 'node:test'
import { apiKeySchema } from '../types'
import {
  API_KEY_FORM_DEFAULT_VALUES,
  getApiKeyFormDefaultValues,
  transformFormDataToPayload,
  transformApiKeyToFormDefaults,
} from './api-key-form'

test('new keys default to group chains with an authorized initial group', () => {
  const defaults = getApiKeyFormDefaultValues(['kimi', 'default', 'auto'])
  assert.equal(defaults.group, '__group_chain__')
  assert.deepEqual(defaults.group_chain, ['default'])
  assert.deepEqual(getApiKeyFormDefaultValues(['auto', 'kimi']).group_chain, [
    'kimi',
  ])
  assert.deepEqual(getApiKeyFormDefaultValues(['auto']).group_chain, [])
})

test('group chain payload preserves order and excludes single and auto modes', () => {
  const payload = transformFormDataToPayload({
    ...API_KEY_FORM_DEFAULT_VALUES,
    group: '__group_chain__',
    group_chain: ['kimi', 'default'],
  })
  assert.equal(payload.group, '')
  assert.deepEqual(payload.group_chain, ['kimi', 'default'])
  assert.equal(payload.cross_group_retry, false)
  const single = transformFormDataToPayload({
    ...API_KEY_FORM_DEFAULT_VALUES,
    group: 'default',
    group_chain: ['kimi'],
  })
  assert.deepEqual(single.group_chain, [])
  assert.equal(single.group, 'default')
})

test('editing a saved chain retains mode and order', () => {
  const key = apiKeySchema.parse({
    id: 1,
    name: 'key',
    key: 'masked',
    status: 1,
    remain_quota: 0,
    used_quota: 0,
    unlimited_quota: true,
    expired_time: -1,
    created_time: 0,
    accessed_time: 0,
    model_limits_enabled: false,
    group: '',
    group_chain: ['kimi', 'default'],
  })
  const form = transformApiKeyToFormDefaults(key)
  assert.equal(form.group, '__group_chain__')
  assert.deepEqual(form.group_chain, ['kimi', 'default'])
  assert.deepEqual(transformFormDataToPayload(form).group_chain, [
    'kimi',
    'default',
  ])
})
