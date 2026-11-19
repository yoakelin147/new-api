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
import {
  readPricingGroups,
  movePricingGroup,
  serializePricingGroups,
  applyGroupChanges,
  formatGroupJson,
  groupChoiceNames,
  readRegisteredPricingGroups,
} from './group-pricing-data'

test('JSON member order survives saving, formatting and numeric group names', () => {
  const rows = readPricingGroups(
    '{"b":0.5,"a":1,"new":0.8}',
    '{"b":"customer"}'
  )
  assert.deepEqual(
    rows.map((r) => r.name),
    ['b', 'a', 'new']
  )
  const ordered = movePricingGroup(rows, 'new', 'b')
  const saved = serializePricingGroups(ordered)
  assert.deepEqual(
    readPricingGroups(
      formatGroupJson(saved.GroupRatio, false),
      saved.UserUsableGroups
    ).map((r) => r.name),
    ['new', 'b', 'a']
  )
  assert.deepEqual(
    readPricingGroups(
      formatGroupJson('{"10":1,"2":0.5,"escaped\\"name":1}'),
      '{}'
    ).map((r) => r.name),
    ['10', '2', 'escaped"name']
  )
  assert.deepEqual(ordered[1], rows[0])
})

test('group suggestions preserve draft order and include legacy/custom names once', () => {
  assert.deepEqual(
    readRegisteredPricingGroups(
      '{"draft":0.5,"default":1}',
      '{"draft":"new","usable-only":"old"}'
    ).map((row) => row.name),
    ['draft', 'default']
  )
  const pricing = ['second', 'first', 'new-draft']
  assert.deepEqual(
    groupChoiceNames(pricing, ['old-vip', 'first'], ' future-group '),
    ['second', 'first', 'new-draft', 'old-vip', 'future-group']
  )
  assert.deepEqual(groupChoiceNames(pricing, ['old-vip'], 'first'), [
    'second',
    'first',
    'new-draft',
    'old-vip',
  ])
  assert.deepEqual(pricing, ['second', 'first', 'new-draft'])
  assert.deepEqual(groupChoiceNames([], [' old-vip '], ' old-vip '), [
    ' old-vip ',
  ])
})

test('batch changes preserve unselected groups and unspecified visibility', () => {
  const rows = readPricingGroups('{"a":1,"b":0.5,"c":0.8}', '{"b":"customer"}')
  const changed = applyGroupChanges(rows, new Set(['a', 'b']), { ratio: '0.3' })
  assert.deepEqual(changed, [
    { name: 'a', ratio: '0.3', selectable: false, description: '' },
    { name: 'b', ratio: '0.3', selectable: true, description: 'customer' },
    rows[2],
  ])
  assert.throws(() => readPricingGroups('{broken', '{}'))
  assert.throws(() => serializePricingGroups([{ ...rows[0], ratio: '-1' }]))
  assert.throws(() => serializePricingGroups([{ ...rows[0], ratio: '' }]))
  assert.throws(() => serializePricingGroups([rows[0], rows[0]]))
  const legacy = readPricingGroups('{" legacy ":0.5,"other":1}', '{}')
  assert.deepEqual(
    Object.keys(JSON.parse(serializePricingGroups(legacy).GroupRatio)),
    [' legacy ', 'other']
  )
})
