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

export type AgentQuotaAdjustmentMode = 'add' | 'subtract' | 'override'
export type AgentQuotaOperation = 'allocate' | 'reclaim' | 'override'
export type AgentQuotaModeLabel = 'Add' | 'Subtract' | 'Override'

export function agentQuotaOperationForMode(
  mode: AgentQuotaAdjustmentMode
): AgentQuotaOperation {
  switch (mode) {
    case 'add':
      return 'allocate'
    case 'subtract':
      return 'reclaim'
    case 'override':
      return 'override'
  }
}

export function agentQuotaModeLabel(
  mode: AgentQuotaAdjustmentMode
): AgentQuotaModeLabel {
  switch (mode) {
    case 'add':
      return 'Add'
    case 'subtract':
      return 'Subtract'
    case 'override':
      return 'Override'
  }
}

export function agentQuotaModeForOperation(
  operation: string
): AgentQuotaAdjustmentMode | null {
  switch (operation) {
    case 'allocate':
      return 'add'
    case 'reclaim':
      return 'subtract'
    case 'override':
      return 'override'
    default:
      return null
  }
}

export function quotaAfterAgentAdjustment(
  currentQuota: number,
  amount: number,
  mode: AgentQuotaAdjustmentMode
): number {
  switch (mode) {
    case 'add':
      return currentQuota + amount
    case 'subtract':
      return currentQuota - amount
    case 'override':
      return amount
  }
}

export function canSubmitAgentQuotaAdjustment(
  currentQuota: number,
  amount: number,
  amountEntered: boolean,
  mode: AgentQuotaAdjustmentMode
): boolean {
  if (!amountEntered || amount < 0) return false
  if (mode === 'override') return true
  if (amount === 0) return false
  return mode !== 'subtract' || amount <= currentQuota
}
