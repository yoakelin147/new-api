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
import axios, { AxiosError, type AxiosAdapter } from 'axios'
import assert from 'node:assert/strict'
import { test } from 'node:test'
import { toast } from 'sonner'
import { api } from './api'

test('canceling a GET neither shows an error nor cancels a replacement GET', async () => {
  const messages: unknown[] = []
  const showError = toast.error
  toast.error = (message) => messages.push(message)
  try {
    const adapter: AxiosAdapter = async (config) => ({
      config,
      data: { success: true },
      headers: {},
      status: 200,
      statusText: 'OK',
    })
    const previous = new AbortController()
    const next = new AbortController()
    const url = '/api/agents/transfers?p=1'
    const canceled = api.get(url, { signal: previous.signal, adapter })
    previous.abort()
    const replacement = api.get(url, { signal: next.signal, adapter })
    const [first, second] = await Promise.allSettled([canceled, replacement])
    assert.ok(first.status === 'rejected' && axios.isCancel(first.reason))
    assert.deepEqual(messages, [])
    assert.ok(second.status === 'fulfilled')
    assert.deepEqual(second.value.data, { success: true })

    const timeoutAdapter: AxiosAdapter = async (config) => {
      throw new AxiosError('Request timed out', AxiosError.ECONNABORTED, config)
    }
    await assert.rejects(api.get(url, { adapter: timeoutAdapter }), {
      code: AxiosError.ECONNABORTED,
    })
    assert.deepEqual(messages, ['Request timed out'])
  } finally {
    toast.error = showError
  }
})
