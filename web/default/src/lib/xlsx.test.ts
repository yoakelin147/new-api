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
import { createXlsxWorkbook } from './xlsx.ts'

test('creates a valid xlsx package with reusable sheet rows', () => {
  const workbook = createXlsxWorkbook({
    sheets: [
      {
        name: 'Ledger',
        freezeHeader: true,
        rows: [
          ['Customer', 'Amount'],
          ['alice', 12.5],
        ],
      },
    ],
  })

  assert.deepEqual(Array.from(workbook.subarray(0, 4)), [80, 75, 3, 4])
  const content = new TextDecoder().decode(workbook)
  assert.match(content, /<sheet name="Ledger"/)
  assert.match(content, /<t>Customer<\/t>/)
  assert.match(content, /<t>alice<\/t>/)
  assert.match(content, /<v>12.5<\/v>/)
  assert.match(content, /ySplit="1"/)
})
