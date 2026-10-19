/* Copyright (C) 2023-2026 QuantumNous */
import assert from 'node:assert/strict'
import { test } from 'node:test'
import { channelSchema } from '../types'
import {
  channelFormSchema,
  CHANNEL_FORM_DEFAULT_VALUES,
  transformChannelToFormDefaults,
  transformFormDataToCreatePayload,
  transformFormDataToUpdatePayload,
} from './channel-form'

test('DeepSeek compatibility defaults off and survives channel create/edit', () => {
  assert.equal(CHANNEL_FORM_DEFAULT_VALUES.deepseek_tool_compatibility, false)
  const form = {
    ...CHANNEL_FORM_DEFAULT_VALUES,
    type: 1,
    name: 'mixed models',
    key: 'test-placeholder',
    models: 'deepseek-v4-pro,gpt-5.5',
    group: ['default'],
    deepseek_tool_compatibility: true,
    request_path_rewrite: JSON.stringify([
      {
        conditions: { request_path: '/v1/tools/search' },
        target_path: '/search',
      },
      {
        conditions: { request_path: '/v1/tools/fetch' },
        target_path: '/fetch',
      },
    ]),
  }
  assert.equal(channelFormSchema.safeParse(form).success, true)
  const payload = transformFormDataToCreatePayload(form)
  const setting = JSON.parse(payload.channel.setting || '{}')
  assert.equal(setting.deepseek_tool_compatibility, true)
  assert.equal(setting.request_path_rewrite.length, 2)
  const channel = channelSchema.parse({
    ...payload.channel,
    other: '',
    remark: '',
    id: 1,
    created_time: 0,
    test_time: 0,
    response_time: 0,
    balance_updated_time: 0,
  })
  const loaded = transformChannelToFormDefaults(channel)
  assert.equal(loaded.deepseek_tool_compatibility, true)
  const update = transformFormDataToUpdatePayload(
    { ...loaded, deepseek_tool_compatibility: false },
    1
  )
  assert.equal(
    JSON.parse(update.setting || '{}').deepseek_tool_compatibility,
    false
  )
  const otherType = transformFormDataToCreatePayload({ ...form, type: 43 })
  assert.equal(
    JSON.parse(otherType.channel.setting || '{}').deepseek_tool_compatibility,
    false
  )
})
