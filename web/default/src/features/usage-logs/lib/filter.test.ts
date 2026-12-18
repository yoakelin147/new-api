import assert from 'node:assert/strict'
import { test } from 'node:test'
import { buildSearchParams } from './filter'
import { buildQueryParams } from './utils'

test('common filters strip only outer whitespace and omit whitespace-only filters', () => {
  const filters = {
    model: '  a b  ',
    token: '  token 1\t',
    group: '\u3000 team \u3000',
    username: '  John Smith ',
    channel: '  3 ',
    requestId: '  req1\n',
    upstreamRequestId: '  ref2  ',
  }
  assert.deepEqual(buildSearchParams(filters, 'common'), {
    model: 'a b',
    token: 'token 1',
    group: 'team',
    username: 'John Smith',
    channel: '3',
    requestId: 'req1',
    upstreamRequestId: 'ref2',
  })
  assert.deepEqual(
    buildSearchParams(
      { token: '  ', username: '\t', channel: '\u3000' },
      'common'
    ),
    {}
  )
  assert.equal(filters.channel, '  3 ')
})
test('task and drawing filters preserve dates and internal spaces', () => {
  const startTime = new Date(1700000000000)
  assert.deepEqual(
    buildSearchParams(
      { startTime, taskId: '  job x  ', channel: ' 9 ' },
      'task'
    ),
    { startTime: startTime.getTime(), filter: 'job x', channel: '9' }
  )
  assert.deepEqual(
    buildSearchParams({ mjId: '\tmj-009  ', channel: '  ' }, 'drawing'),
    { filter: 'mj-009' }
  )
})
test('log list, stats and export query strings trim text without dropping numeric zero', () => {
  const params = buildQueryParams({
    p: 0,
    token_name: ' team key ',
    request_id: '  ',
    mj_id: ' a ',
    task_id: ' b ',
    group: '\u3000group ',
    upstream_request_id: '\tx\t',
  })
  assert.deepEqual(Object.fromEntries(params), {
    p: '0',
    token_name: 'team key',
    mj_id: 'a',
    task_id: 'b',
    group: 'group',
    upstream_request_id: 'x',
  })
})
