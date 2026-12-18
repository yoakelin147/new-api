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
import { formatTimestampToDate } from '@/lib/format'
import type {
  CostStatisticsData,
  CostStatisticsFilters,
  CostStatisticsType,
} from '../types'
import { costBillQuotaUsd, type XlsxCell } from './export-data'

function formatCostExportDateTime(timestamp: number) {
  return formatTimestampToDate(timestamp).slice(0, 19)
}

function formatExportDay(timestamp: number) {
  const formatted = formatTimestampToDate(timestamp).slice(0, 10)
  if (formatted === '-') return ''
  return formatted.replaceAll('-', '')
}

export function getCostExportInfoRows(
  data: CostStatisticsData,
  filters: CostStatisticsFilters,
  includeVideo: boolean,
  reconcile: boolean,
  subjectLabel?: string
): XlsxCell[][] {
  return [
    ['费用导出说明'],
    ['导出时间', formatCostExportDateTime(Math.floor(Date.now() / 1000))],
    [
      '时间范围',
      `${formatExportDay(data.start_timestamp)} ~ ${formatExportDay(data.end_timestamp)}`,
    ],
    ['用户', subjectLabel || filters.username || '全部'],
    ['类型', getCostExportFilterTypeLabel(filters.type)],
    [
      '聚合粒度',
      (data.granularity ?? filters.granularity) === 'month' ? '按月' : '按日',
    ],
    ['记录数', String(data.total)],
    ['原价合计 ($)', costBillQuotaUsd(data.summary.original_quota ?? 0)],
    [
      '原价口径',
      data.summary.original_estimated ? '含按历史倍率折算' : '请求原价快照',
    ],
    ...((filters.agent_id || subjectLabel) &&
    (data.summary.agent_cost_quota != null ||
      data.summary.agent_own_quota != null)
      ? [
          [
            '客户用量合同金额 ($)',
            costBillQuotaUsd(data.summary.agent_cost_quota ?? 0),
          ],
          [
            '代理商自用 ($)',
            costBillQuotaUsd(data.summary.agent_own_quota ?? 0),
          ],
          [
            '合同对账合计 ($)',
            costBillQuotaUsd(
              (data.summary.agent_cost_quota ?? 0) +
                (data.summary.agent_own_quota ?? 0)
            ),
          ],
        ]
      : []),
    [''],
    ['字段与计算口径'],
    ['费用 ($)', '实际扣费金额（最终价格），退款记录按负数统计'],
    [
      '原价 ($)',
      '模型定价按同一用量、分组倍率 1× 计算；无原价快照的历史记录按当时分组倍率折算。客户账单含预扣及差额；平台对账按任务完成结算时间统计。',
    ],
    ...(reconcile
      ? [
          [
            '核算状态',
            '已核算表示已有合同金额，待核算表示暂未取得合同金额。代理商自用单独汇总，非代理商记录不适用。此列不表示是否已付款。',
          ],
        ]
      : []),
    ['分组倍率', '分组折扣倍率，小于 1 表示折扣'],
    ['缓存 Token', '缓存读取 + 缓存写入（通用/5m）+ 缓存写入1h'],
    [
      '输入 Token（不含缓存）',
      '按原价计费的输入 Token；Claude 类模型的“提示词 Token”本身已不含缓存，其余模型为提示词 Token 减去缓存读取与缓存写入；汇总（按小时/按天）导出中，本列在功能上线前的历史周期显示为 0，需管理员对该时间范围触发重算后才会补全',
    ],
    [
      '计费模式',
      includeVideo
        ? '按量倍率 / 按次计费 / 动态计费 / 视频Token计费'
        : '按量倍率 / 按次计费 / 动态计费',
    ],
    ...(includeVideo
      ? [
          [
            '视频计费阶段',
            '预扣 / 结算 / 失败退款 / 待核对；各阶段独立聚合，不代表重复发起请求',
          ],
          [
            '请求数与视频结算任务数',
            '视频任务仅在预扣时计入请求数；结算行请求数为0，完成结算的任务计入视频结算任务数',
          ],
          [
            '预估视频 Token',
            '仅汇总预扣记录中的预估用量；结算、退款及待核对行不重复统计预估值',
          ],
          [
            '实际视频 Token',
            '仅汇总已完成结算的上游视频用量，包括补扣和差额退款；与补全Token为同一份用量，不要相加',
          ],
          [
            '视频单价 ($/1M)',
            '日志保存的视频历史有效单价；用于核对，不用于重新计算本行费用',
          ],
          [
            '视频费用',
            '预扣行费用为预扣金额，结算行费用仅为差额；范围包含预扣及后续调整时，合计得到最终费用；跨日、跨月或仅筛选消耗/退款时应分别核对',
          ],
        ]
      : []),
    [
      'Token 单价',
      '统一导出实际 $ / 1M 单价：按量倍率由模型倍率换算，动态计费按每条日志保存的表达式与匹配阶梯解析',
    ],
    ['类型枚举', '消耗 / 退款'],
    ['单价单位', '$ / 1M tokens 或 $ / 次'],
    [
      '统计延迟',
      '统计数据每 20 分钟按已完成小时聚合一次，今日数据最长延迟约 1.5 小时',
    ],
  ]
}

function getCostExportFilterTypeLabel(type: CostStatisticsType) {
  switch (type) {
    case 'consume':
      return '消耗'
    case 'refund':
      return '退款'
    default:
      return '全部'
  }
}
