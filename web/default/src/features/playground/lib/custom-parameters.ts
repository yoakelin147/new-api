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
export function parseCustomParameters(value: string): Record<string, unknown> {
  if (!value.trim()) return {}

  let parsed: unknown
  try {
    parsed = JSON.parse(value)
  } catch {
    throw new Error('Custom parameters must be valid JSON.')
  }
  if (parsed === null || typeof parsed !== 'object' || Array.isArray(parsed)) {
    throw new Error('Custom parameters must be a JSON object.')
  }
  const parameters = parsed as Record<string, unknown>
  if (
    ['model', 'group', 'messages'].some((key) => Object.hasOwn(parameters, key))
  ) {
    throw new Error(
      'Model, group, and messages are set by the playground. Remove them from custom parameters.'
    )
  }
  if (
    Object.hasOwn(parameters, 'stream') &&
    typeof parameters.stream !== 'boolean'
  ) {
    throw new Error('The stream parameter must be true or false.')
  }
  return parameters
}
