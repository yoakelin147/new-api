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
import { parseTiersFromExpr, combineBillingExpr } from './billing-expr'
import { evalExprLocally } from './tier-expr'
import {
  generateVideoExpr,
  tryParseVideoExpr,
  videoExpressionTemplates,
  videoPriceDisplayRows,
} from './video-expr'

describe('visual video expression templates', () => {
  test('all four templates round-trip and expose their eight price branches', () => {
    const templates = videoExpressionTemplates()
    assert.equal(templates.length, 4)
    for (const template of templates) {
      const config = tryParseVideoExpr(template.expr)
      assert.ok(config)
      assert.equal(generateVideoExpr(config), template.expr)
      const tiers = parseTiersFromExpr(
        combineBillingExpr(
          template.expr,
          '(hour("Asia/Shanghai") >= 0 ? 1 : 1)'
        )
      )
      assert.equal(tiers.length, 8)
      assert.equal(
        Number(tiers[0].outputPrice),
        Number(config.prices[0].no_video)
      )
      const result = evalExprLocally(template.expr, 0, 1000, {
        cacheReadTokens: 0,
        cacheCreateTokens: 0,
        cacheCreate1hTokens: 0,
        imageTokens: 0,
        imageOutputTokens: 0,
        audioInputTokens: 0,
        audioOutputTokens: 0,
      })
      assert.equal(result.error, null)
      assert.equal(result.cost, Number(config.prices[1].no_video) * 1000)
    }
  })
  test('custom model mappings persist and empty prices cannot become free', () => {
    const config = tryParseVideoExpr(videoExpressionTemplates()[0].expr)
    assert.ok(config)
    config.usage_field = 'data.usage.bill'
    config.reserved_tokens = '50000'
    config.default_resolution = 'hd'
    config.prices = [
      { resolution: 'hd', no_video: '40', has_video: '25' },
      { resolution: 'default', no_video: '50', has_video: '30' },
    ]
    assert.deepEqual(tryParseVideoExpr(generateVideoExpr(config)), config)
    config.prices[0].no_video = ''
    assert.equal(generateVideoExpr(config), '')
  })
  test('specification names survive expression editing without changing charges', () => {
    const config = tryParseVideoExpr(videoExpressionTemplates()[0].expr)
    assert.ok(config)
    config.no_video_name = '基础生成（无参考）'
    config.has_video_name = '参考视频生成'
    const expression = generateVideoExpr(config)
    assert.deepEqual(tryParseVideoExpr(expression), config)
    const extras = {
      cacheReadTokens: 0,
      cacheCreateTokens: 0,
      cacheCreate1hTokens: 0,
      imageTokens: 0,
      imageOutputTokens: 0,
      audioInputTokens: 0,
      audioOutputTokens: 0,
    }
    const result = evalExprLocally(expression, 0, 1000, extras, new Date(), {
      resolution: '1080p',
      hasReference: true,
    })
    assert.equal(result.cost, 31000)
    assert.equal(result.matchedTier, '1080p / 参考视频生成')
    config.has_video_name = config.no_video_name
    assert.equal(generateVideoExpr(config), '')
  })
  test('only equal 480p and 720p prices are merged for display', () => {
    const config = tryParseVideoExpr(videoExpressionTemplates()[1].expr)
    assert.ok(config)
    const rows = videoPriceDisplayRows(config)
    assert.deepEqual(
      rows.map((row) => row.resolutions),
      [['480p', '720p'], ['1080p'], ['4k']]
    )
    config.prices[1].has_video = '23'
    assert.equal(videoPriceDisplayRows(config).length, 4)
  })
})
