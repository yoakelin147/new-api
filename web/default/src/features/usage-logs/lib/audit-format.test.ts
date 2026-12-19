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
import zh from '@/i18n/locales/zh.json'
import i18next from 'i18next'
import assert from 'node:assert/strict'
import { test } from 'node:test'
import { renderAuditContent } from './format'
import { managedCustomerOption } from './utils'

test('sales sees reseller usernames without suffixes, customer attribution without numeric search hints', () => {
  const reseller = {
    id: 'u_owner.abcd',
    username: 'daili3',
    display_name: '代理商3',
    role: 6,
    status: 1,
  }
  const customer = {
    id: 'u_buyer.abcd',
    username: 'kehu5',
    agent_name: '代理商3',
    status: 1,
  }
  assert.equal(managedCustomerOption(reseller).label, 'daili3')
  assert.equal(managedCustomerOption(customer).label, 'kehu5（代理商3）')
  assert.ok(!managedCustomerOption(reseller).keywords.includes(reseller.id))
  assert.ok(
    !managedCustomerOption({ ...customer, id: 982765 }).keywords.includes(
      '982765'
    )
  )
})

test('translates reseller and related audit actions, including older records', async () => {
  const i18n = i18next.createInstance()
  await i18n.init({ lng: 'zh', resources: { zh }, nsSeparator: false })
  for (const [action, params, expected] of [
    ['agent.customer_created', {}, '创建客户'],
    ['agent.customer_disabled', {}, '禁用客户'],
    ['agent.customer_enabled', {}, '启用客户'],
    ['agent.customer_quota_allocated', {}, '划拨客户额度'],
    ['agent.customer_quota_reclaimed', {}, '收回客户额度'],
    ['agent.customer_group_pricing_updated', {}, '变更客户用户组及定价'],
    ['agent.reconciliation_exported', {}, '导出平台对账单'],
    ['agent.bills_exported', {}, '导出客户账单'],
    ['agent.customer_updated', {}, '更新客户资料'],
    ['user.update', { username: 'daili3' }, '更新用户 daili3'],
    ['agent.customer_password_reset', {}, '代理商重置客户密码'],
    ['user.password_reset', {}, '管理员重置用户密码'],
    ['agent.customer_pricing_updated', {}, '更新客户定价'],
    ['agent.customer_group_changed', {}, '切换客户用户组'],
    ['agent.customers_group_changed', { count: 3 }, '批量换组：3 位客户'],
    ['agent.user_group_saved', { create: true }, '创建用户组'],
    ['agent.user_group_saved', { create: false }, '更新用户组'],
    ['agent.user_group_deleted', {}, '删除用户组'],
    ['agent.pricing_updated', {}, '更新代理商合同倍率'],
    ['agent.wallet_adjusted', { mode: 'add' }, '增加代理商额度'],
    ['agent.wallet_adjusted', { mode: 'subtract' }, '扣减代理商额度'],
    ['agent.wallet_adjusted', { mode: 'override' }, '调整代理商余额'],
    ['cost_statistics.query', {}, '查询费用统计'],
    ['generic', { method: 'PUT', route: '/internal' }, '管理操作'],
    ['agent.future_action', {}, '管理操作'],
  ] as const) {
    assert.equal(
      renderAuditContent({ op: { action, params } }, i18n.t),
      expected,
      action
    )
  }
  assert.equal(
    renderAuditContent(null, i18n.t, 'agent.customer_created'),
    '创建客户'
  )
  assert.equal(renderAuditContent(null, i18n.t, 'Historical prose'), null)
  const admin_info = { admin_username: 'north', admin_role: 6 }
  assert.equal(
    renderAuditContent(
      { admin_info, op: { action: 'agent.customer_disabled' } },
      i18n.t
    ),
    '代理商 north · 禁用客户'
  )
  assert.equal(
    renderAuditContent(
      {
        admin_info,
        op: {
          action: 'agent.operation_failed',
          params: { operation: 'agent.customer_enabled' },
        },
      },
      i18n.t
    ),
    '代理商 north · 失败 · 启用客户'
  )
  assert.equal(
    renderAuditContent(
      {
        admin_info,
        op: { action: 'agent.customer_pricing_updated' },
        audit_info: { agent: { rates: {}, replace_rates: true } },
      },
      i18n.t
    ),
    '代理商 north · 恢复分组定价'
  )
  assert.match(
    renderAuditContent(
      {
        op: {
          action: 'user.manage',
          params: { action: 'disable', username: 'u', id: 4 },
        },
      },
      i18n.t
    ) ?? '',
    /禁用/
  )
  assert.match(
    renderAuditContent(
      { op: { action: 'login', params: { method: 'password' } } },
      i18n.t
    ) ?? '',
    /密码/
  )
})
