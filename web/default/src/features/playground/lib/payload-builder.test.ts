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
import { DEFAULT_CONFIG, DEFAULT_PARAMETER_ENABLED } from '../constants'
import {
  createUserMessage,
  createLoadingAssistantMessage,
} from './message-utils'
import { buildChatCompletionPayload } from './payload-builder'

describe('playground custom parameters', () => {
  const messages = [createUserMessage('hello'), createLoadingAssistantMessage()]
  test('disabled mode keeps normal enabled parameters', () => {
    const payload = buildChatCompletionPayload(
      messages,
      {
        ...DEFAULT_CONFIG,
        custom_parameters: '{invalid}',
      },
      DEFAULT_PARAMETER_ENABLED
    )
    assert.equal(payload.temperature, DEFAULT_CONFIG.temperature)
    assert.equal(payload.custom_parameters, undefined)
  })
  test('custom mode omits standard parameters and preserves zero, false and nested values', () => {
    const payload = buildChatCompletionPayload(
      messages,
      {
        ...DEFAULT_CONFIG,
        custom_parameters_enabled: true,
        custom_parameters:
          '{"temperature":0,"stream":false,"store":false,"max_completion_tokens":64,"reasoning":{"effort":"high"}}',
      },
      DEFAULT_PARAMETER_ENABLED
    )
    assert.deepEqual(payload, {
      model: DEFAULT_CONFIG.model,
      group: DEFAULT_CONFIG.group,
      messages: [{ role: 'user', content: 'hello' }],
      stream: false,
      temperature: 0,
      store: false,
      max_completion_tokens: 64,
      reasoning: { effort: 'high' },
    })
  })
  test('empty JSON uses only model, group, messages and the default stream mode', () => {
    const payload = buildChatCompletionPayload(
      messages,
      {
        ...DEFAULT_CONFIG,
        custom_parameters_enabled: true,
        custom_parameters: '{}',
      },
      DEFAULT_PARAMETER_ENABLED
    )
    assert.deepEqual(Object.keys(payload).sort(), [
      'group',
      'messages',
      'model',
      'stream',
    ])
    assert.equal(payload.stream, DEFAULT_CONFIG.stream)
  })
  test('invalid JSON, non-objects, reserved fields and an invalid stream fail before sending', () => {
    for (const custom_parameters of [
      '{',
      'null',
      '[]',
      '1',
      '{"model":"other"}',
      '{"messages":[]}',
      '{"group":"other"}',
      '{"stream":"false"}',
    ]) {
      assert.throws(() =>
        buildChatCompletionPayload(
          messages,
          {
            ...DEFAULT_CONFIG,
            custom_parameters_enabled: true,
            custom_parameters,
          },
          DEFAULT_PARAMETER_ENABLED
        )
      )
    }
  })
})
