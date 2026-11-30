/* Copyright (C) 2023-2026 QuantumNous */
import assert from 'node:assert/strict'
import { test } from 'node:test'
import {
  channelFormSchema,
  CHANNEL_FORM_DEFAULT_VALUES,
  transformFormDataToCreatePayload,
} from './channel-form'

test('Seedance task rewrites validate and survive channel creation', () => {
  const rules = [
    {
      conditions: { request_path: '/v1/seedance/assets' },
      target_path: '/vendor/asset-library',
      asset_query_method: 'GET',
    },
    {
      conditions: {
        request_path: '/api/v3/contents/generations/tasks/{task_id}',
      },
      target_path: '/seedance/query/{task_id}',
    },
    {
      conditions: { request_path: '/api/v3/contents/generations/tasks' },
      target_path: '/seedance/api/v3/contents/generations/tasks',
    },
  ]
  const form = {
    ...CHANNEL_FORM_DEFAULT_VALUES,
    type: 54,
    name: 'seedance',
    key: 'fake-key',
    models: 'seedance-2-0-mini',
    group: ['default'],
    request_path_rewrite: JSON.stringify(rules),
  }
  assert.equal(channelFormSchema.safeParse(form).success, true)
  for (const rule of [
    { ...rules[0], asset_query_method: 'PUT' },
    { ...rules[0], target_path: '//example.com/assets' },
    { ...rules[0], target_path: '/assets?Action=DeleteAsset' },
    { ...rules[1], asset_query_method: 'GET' },
  ]) {
    assert.equal(
      channelFormSchema.safeParse({
        ...form,
        request_path_rewrite: JSON.stringify([rule]),
      }).success,
      false
    )
  }
  const payload = transformFormDataToCreatePayload(form)
  assert.deepEqual(
    JSON.parse(payload.channel.setting || '{}').request_path_rewrite,
    rules
  )
  assert.equal(
    channelFormSchema.safeParse({
      ...form,
      request_path_rewrite: JSON.stringify([
        {
          conditions: { request_path: '/unsupported' },
          target_path: '/seedance',
        },
      ]),
    }).success,
    false
  )
  assert.equal(
    channelFormSchema.safeParse({
      ...form,
      request_path_rewrite: JSON.stringify([
        {
          conditions: { request_path: '/api/v3/contents/generations/tasks' },
          target_path: '/seedance/{task_id}',
        },
      ]),
    }).success,
    false
  )
})
