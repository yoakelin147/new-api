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
  agentQuotaModeForOperation,
  agentQuotaOperationForMode,
  canSubmitAgentQuotaAdjustment,
  quotaAfterAgentAdjustment,
} from './quota-adjustment.ts'

describe('agent quota adjustment', () => {
  test('maps the three adjustment modes to compatible API operations', () => {
    assert.deepEqual(
      (['add', 'subtract', 'override'] as const).map(
        agentQuotaOperationForMode
      ),
      ['allocate', 'reclaim', 'override']
    )
  })

  test('preserves unknown historical operations for diagnostics', () => {
    assert.equal(agentQuotaModeForOperation('legacy'), null)
  })

  test('calculates add, subtract, and override previews', () => {
    assert.deepEqual(
      (['add', 'subtract', 'override'] as const).map((mode) =>
        quotaAfterAgentAdjustment(300, 100, mode)
      ),
      [400, 200, 100]
    )
  })

  test('allows zero only when overriding a customer balance', () => {
    assert.equal(canSubmitAgentQuotaAdjustment(300, 0, true, 'add'), false)
    assert.equal(canSubmitAgentQuotaAdjustment(300, 0, true, 'subtract'), false)
    assert.equal(canSubmitAgentQuotaAdjustment(300, 0, true, 'override'), true)
  })

  test('rejects subtracting more than the customer balance', () => {
    assert.equal(
      canSubmitAgentQuotaAdjustment(300, 301, true, 'subtract'),
      false
    )
    assert.equal(
      canSubmitAgentQuotaAdjustment(300, 300, true, 'subtract'),
      true
    )
  })
})
