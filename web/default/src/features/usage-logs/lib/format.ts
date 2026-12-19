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
import { formatLogQuota } from '@/lib/format'
import { getRoleLabelKey, ROLE } from '@/lib/roles'
import type { StatusBadgeProps } from '@/components/status-badge'
import {
  BILLING_PRICING_VARS,
  normalizeTierLabel,
  parseTiersFromExpr,
  type ParsedTier,
} from '@/features/pricing/lib/billing-expr'
import type { UsageLog } from '../data/schema'
import type { LogOtherData } from '../types'

export { normalizeTierLabel }

const PARAM_OVERRIDE_ACTION_MAP: Record<string, string> = {
  set: 'Set',
  delete: 'Delete',
  copy: 'Copy',
  move: 'Move',
  append: 'Append',
  prepend: 'Prepend',
  trim_prefix: 'Trim Prefix',
  trim_suffix: 'Trim Suffix',
  ensure_prefix: 'Ensure Prefix',
  ensure_suffix: 'Ensure Suffix',
  trim_space: 'Trim Space',
  to_lower: 'To Lower',
  to_upper: 'To Upper',
  replace: 'Replace',
  regex_replace: 'Regex Replace',
  set_header: 'Set Header',
  delete_header: 'Delete Header',
  copy_header: 'Copy Header',
  move_header: 'Move Header',
  pass_headers: 'Pass Headers',
  sync_fields: 'Sync Fields',
  return_error: 'Return Error',
}

/**
 * Get localized label for a param override action
 */
export function getParamOverrideActionLabel(
  action: string,
  t: (key: string) => string
): string {
  const key = PARAM_OVERRIDE_ACTION_MAP[action.toLowerCase()]
  return key ? t(key) : action
}

/**
 * Parse a param override audit line into action and content
 */
export function parseAuditLine(
  line: string
): { action: string; content: string } | null {
  if (typeof line !== 'string') return null
  const firstSpace = line.indexOf(' ')
  if (firstSpace <= 0) return { action: line, content: line }
  return {
    action: line.slice(0, firstSpace),
    content: line.slice(firstSpace + 1),
  }
}

/**
 * Check if the log is a violation fee log
 */
export function isViolationFeeLog(other: LogOtherData | null): boolean {
  if (!other) return false
  return (
    other.violation_fee === true ||
    Boolean(other.violation_fee_code) ||
    Boolean(other.violation_fee_marker)
  )
}

/**
 * Parse the 'other' field from JSON string to object
 */
export function parseLogOther(other: string): LogOtherData | null {
  if (!other) return null
  try {
    return JSON.parse(other) as LogOtherData
  } catch (error) {
    // eslint-disable-next-line no-console
    console.error('Failed to parse log other field:', error)
    return null
  }
}

const STREAM_END_REASON_LABELS: Record<string, string> = {
  client_gone: 'Client Disconnected',
  timeout: 'Stream Timeout',
  scanner_error: 'Upstream Stream Read Error',
  handler_stop: 'Stream Handler Error',
  panic: 'Stream Processing Panic',
  ping_fail: 'Stream Keepalive Error',
}

export function getStreamEndReasonLabel(
  reason: string | undefined,
  t: (key: string) => string
): string {
  if (!reason) return t('Unknown Stream Error')
  const label = STREAM_END_REASON_LABELS[reason]
  return label ? t(label) : reason
}

/**
 * Get time color based on duration (in seconds)
 */
export function getTimeColor(
  seconds: number
): 'success' | 'warning' | 'danger' {
  if (seconds < 10) return 'success'
  if (seconds < 30) return 'warning'
  return 'danger'
}

/**
 * Get first-response-token color based on latency (in seconds)
 */
export function getFirstResponseTimeColor(
  seconds: number
): 'success' | 'warning' | 'danger' {
  if (seconds < 5) return 'success'
  if (seconds < 10) return 'warning'
  return 'danger'
}

/**
 * Get throughput color based on generated tokens per second
 */
export function getThroughputColor(
  tokensPerSecond: number
): 'success' | 'warning' | 'danger' {
  if (tokensPerSecond >= 30) return 'success'
  if (tokensPerSecond >= 15) return 'warning'
  return 'danger'
}

/**
 * Get response color using throughput only when enough output tokens exist.
 */
export function getResponseTimeColor(
  seconds: number,
  completionTokens: number
): 'success' | 'warning' | 'danger' {
  if (completionTokens < 100 || seconds <= 0) return getTimeColor(seconds)
  return getThroughputColor(completionTokens / seconds)
}

/**
 * Format model name with mapping indicator
 */
export function formatModelName(log: UsageLog): {
  name: string
  isMapped: boolean
  actualModel?: string
} {
  const other = parseLogOther(log.other)
  const isMapped = !!(
    other?.is_model_mapped &&
    other?.upstream_model_name &&
    other.upstream_model_name !== ''
  )

  return {
    name: log.model_name,
    isMapped,
    actualModel: isMapped ? other.upstream_model_name : undefined,
  }
}

/**
 * Decode a base64-encoded billing expression. Safely returns an empty string
 * when the input is missing or malformed (e.g. legacy logs without expr_b64).
 */
export function decodeBillingExprB64(exprB64: string | undefined): string {
  if (!exprB64) return ''
  try {
    const binaryString =
      typeof window !== 'undefined'
        ? window.atob(exprB64)
        : Buffer.from(exprB64, 'base64').toString('binary')
    const bytes = new Uint8Array(binaryString.length)

    for (let i = 0; i < binaryString.length; i++) {
      bytes[i] = binaryString.charCodeAt(i)
    }

    if (typeof TextDecoder !== 'undefined') {
      return new TextDecoder().decode(bytes)
    }

    return decodeURIComponent(
      Array.prototype.map
        .call(bytes, (byte: number) => '%' + byte.toString(16).padStart(2, '0'))
        .join('')
    )
  } catch {
    return ''
  }
}

/**
 * Resolve which parsed tier corresponds to the matched_tier label in a log
 * entry. Missing or unknown labels do not fall back to another tier because
 * that would display guessed unit prices.
 */
export function resolveMatchedTier(
  tiers: ParsedTier[],
  matchedLabel: string | undefined
): ParsedTier | null {
  if (tiers.length === 0) return null
  if (!matchedLabel) return null
  const found = tiers.find((tier) => {
    const l1 = normalizeTierLabel(tier.label)
    const l2 = normalizeTierLabel(matchedLabel)
    return l1 === l2 && l1 !== ''
  })
  return found || null
}

/**
 * Tiered pricing summary derived from an `other` log payload using the
 * billing-expression library. Returns null when the entry is not a tiered
 * billing log or the expression failed to parse.
 */
export interface TieredBillingSummary {
  tiers: ParsedTier[]
  tier: ParsedTier
  priceEntries: Array<{ field: string; shortLabel: string; price: number }>
}

/**
 * Whether the request payload reports any cache-related token usage. Used to
 * suppress cache pricing rows from the tiered breakdown when the request did
 * not exercise the cache path (mirrors the classic frontend behaviour).
 */
export function hasAnyCacheTokens(
  other: LogOtherData | null | undefined
): boolean {
  if (!other) return false
  return (
    (other.cache_tokens || 0) > 0 ||
    (other.cache_creation_tokens || 0) > 0 ||
    (other.cache_creation_tokens_5m || 0) > 0 ||
    (other.cache_creation_tokens_1h || 0) > 0 ||
    (other.cache_creation_tokens_12h || 0) > 0
  )
}

export function getTieredBillingSummary(
  other: LogOtherData | null
): TieredBillingSummary | null {
  if (!other || other.billing_mode !== 'tiered_expr') return null
  const exprStr = decodeBillingExprB64(other.expr_b64)
  if (!exprStr) return null
  const tiers = parseTiersFromExpr(exprStr)
  const tier = resolveMatchedTier(tiers, other.matched_tier)
  if (!tier) return null

  const cacheTokensPresent = hasAnyCacheTokens(other)

  const priceEntries: TieredBillingSummary['priceEntries'] = []
  for (const v of BILLING_PRICING_VARS) {
    if (!v.field) continue
    if (v.group === 'cache' && !cacheTokensPresent) continue
    const raw = tier[v.field as keyof ParsedTier]
    const price = Number(raw)
    if (Number.isFinite(price) && price > 0) {
      priceEntries.push({
        field: v.field,
        shortLabel: v.shortLabel,
        price,
      })
    }
  }
  return { tiers, tier, priceEntries }
}

/**
 * Calculate duration and return formatted result with color variant
 * @param submitTime - Submit timestamp
 * @param finishTime - Finish timestamp
 * @param unit - Unit of the timestamps ('seconds' or 'milliseconds')
 */
export function formatDuration(
  submitTime?: number,
  finishTime?: number,
  unit: 'seconds' | 'milliseconds' = 'milliseconds'
): { durationSec: number; variant: StatusBadgeProps['variant'] } | null {
  if (!submitTime || !finishTime) return null

  const durationSec =
    unit === 'milliseconds'
      ? (finishTime - submitTime) / 1000
      : finishTime - submitTime

  return { durationSec, variant: durationSec > 60 ? 'red' : 'green' }
}

/**
 * Maps a language-independent audit/login operation `action` to an i18n
 * template string (the template itself is the i18n key, with {{placeholders}}).
 *
 * The backend stores only `action` + structured `params` in `other.op`; the UI
 * renders localized content at display time so audit/login logs are fully
 * translatable instead of being frozen to whatever language was written to DB.
 */
const AUDIT_TEMPLATES: Record<string, string> = {
  login: 'Logged in successfully via {{method}}',
  // User management
  'user.create': 'Created user {{username}} (role {{role}})',
  'user.update': 'Updated user {{username}} (ID: {{id}})',
  'user.delete': 'Deleted user {{username}} (ID: {{id}})',
  'user.manage': 'Performed {{action}} on user {{username}} (ID: {{id}})',
  'user.quota_add': 'Increased user quota by {{quota}}',
  'user.quota_subtract': 'Decreased user quota by {{quota}}',
  'user.quota_override': 'Overrode user quota from {{from}} to {{to}}',
  'user.binding_clear': 'Cleared {{bindingType}} binding for user {{username}}',
  'user.2fa_disable': 'Force-disabled two-factor authentication for the user',
  'user.passkey_register': 'Registered a passkey',
  'user.passkey_delete': 'Deleted a passkey',
  'user.topup_complete': 'Completed top-up order for the user',
  'user.reset_passkey': 'Reset the user passkey',
  'user.password_reset': 'Administrator reset the user password',
  'agent.customer_password_reset': 'Reseller reset the customer password',
  'user.oauth_unbind': 'Removed an OAuth binding for the user',
  // System settings
  'option.update': 'Updated system setting {{key}}',
  'option.payment_compliance': 'Confirmed payment compliance',
  'option.reset_ratio': 'Reset model ratios',
  'option.clear_affinity_cache': 'Cleared channel affinity cache',
  // Custom OAuth
  'custom_oauth.create': 'Created a custom OAuth provider',
  'custom_oauth.update': 'Updated a custom OAuth provider',
  'custom_oauth.delete': 'Deleted a custom OAuth provider',
  // Performance / cache
  'performance.clear_disk_cache': 'Cleared disk cache',
  'performance.gc': 'Triggered garbage collection',
  'performance.clear_logs': 'Cleared log files',
  // Channel
  'channel.create': 'Created channel {{name}} (type {{type}}, count {{count}})',
  'channel.update': 'Updated channel {{name}} (ID: {{id}})',
  'channel.delete': 'Deleted channel {{name}} (ID: {{id}})',
  'channel.delete_batch': 'Batch deleted {{count}} channels',
  'channel.delete_disabled': 'Deleted all disabled channels ({{count}})',
  'channel.key_view': 'Viewed channel key {{name}} (ID: {{id}})',
  'channel.tag_disable': 'Disabled channels with tag {{tag}}',
  'channel.tag_enable': 'Enabled channels with tag {{tag}}',
  'channel.tag_edit': 'Edited channels with tag {{tag}}',
  'channel.tag_batch_set': 'Batch set tag for {{count}} channels',
  'channel.copy':
    'Copied channel (source ID: {{sourceId}}) to {{name}} (new ID: {{id}})',
  'channel.multi_key_manage':
    'Multi-key management {{action}} on channel (ID: {{id}})',
  'channel.upstream_apply':
    'Applied upstream model changes to channel (ID: {{id}})',
  'channel.upstream_apply_all':
    'Applied upstream model changes to {{count}} channels',
  // Redemption codes
  'redemption.create':
    'Created {{count}} redemption codes named {{name}} ({{quota}} each)',
  'redemption.update': 'Updated a redemption code',
  'redemption.delete': 'Deleted a redemption code',
  'redemption.delete_invalid': 'Deleted invalid redemption codes',
  // Prefill groups
  'prefill_group.create': 'Created a prefill group',
  'prefill_group.update': 'Updated a prefill group',
  'prefill_group.delete': 'Deleted a prefill group',
  // Vendors
  'vendor.create': 'Created a vendor',
  'vendor.update': 'Updated a vendor',
  'vendor.delete': 'Deleted a vendor',
  // Model metadata
  'model.create': 'Created a model',
  'model.update': 'Updated a model',
  'model.delete': 'Deleted a model',
  'model.sync_upstream': 'Synced upstream models',
  // Deployments
  'deployment.create': 'Created a deployment',
  'deployment.update': 'Updated a deployment',
  'deployment.delete': 'Deleted a deployment',
  // Subscriptions
  'subscription.plan_create': 'Created a subscription plan',
  'subscription.plan_update': 'Updated a subscription plan',
  'subscription.bind': 'Bound a subscription',
  // Logs
  'log.clear': 'Cleared historical logs',
  // Reseller, sales and billing
  'agent.customer_created': 'Created a reseller customer',
  'agent.customer_disabled': 'Disabled a reseller customer',
  'agent.customer_enabled': 'Enabled a reseller customer',
  'agent.customer_quota_allocated': 'Allocated customer quota',
  'agent.customer_quota_reclaimed': 'Reclaimed customer quota',
  'agent.customer_quota_changed': 'Allocate / reclaim',
  'agent.batch_group_change': 'Batch change user group',
  'agent.customer_group_pricing_updated': 'Changed customer group and pricing',
  'agent.reconciliation_exported': 'Exported reseller reconciliation',
  'agent.bills_exported': 'Exported customer bills',
  'agent.customer_updated': 'Updated reseller customer information',
  'agent.customer_pricing_updated': 'Updated reseller customer pricing',
  'agent.customer_group_changed': 'Changed the customer’s user group',
  'agent.customers_group_changed':
    'Changed the user group for {{count}} reseller customers',
  'agent.user_group_saved': 'Saved a reseller user group',
  'agent.user_group_deleted': 'Deleted a reseller user group',
  'agent.pricing_updated': 'Updated reseller contract rates',
  'agent.wallet_adjusted': 'Adjusted reseller balance',
  'sales.customers_assigned': 'Assigned accounts to sales',
  'sales.customers_removed': 'Removed sales assignments',
  'cost_statistics.query': 'Queried cost statistics',
  generic: 'Management operation',
}

type AuditTranslator = (key: string, opts?: Record<string, unknown>) => string

const AUDIT_PARAMETER_LABELS: Record<string, string> = {
  disable: 'Disable',
  enable: 'Enable',
  delete: 'Delete',
  promote: 'Promote',
  demote: 'Demote',
  disable_key: 'Disable key',
  enable_key: 'Enable key',
  disable_all_keys: 'Disable all keys',
  enable_all_keys: 'Enable all keys',
  delete_key: 'Delete key',
  delete_disabled_keys: 'Delete disabled keys',
}

const LOGIN_METHODS: Record<string, string> = {
  password: 'Password',
  '2fa': 'Two-Factor Authentication',
  passkey: 'Passkey',
  wechat: 'WeChat',
  telegram: 'Telegram',
  unknown: 'Unknown',
}

export function auditLoginMethod(method: string, t: AuditTranslator): string {
  return Object.hasOwn(LOGIN_METHODS, method)
    ? t(LOGIN_METHODS[method])
    : method
}

// Old records sometimes store only a bare action code in content. Keep prose intact.
export function renderAuditContent(
  other: LogOtherData | null | undefined,
  t: AuditTranslator,
  legacyContent?: string
): string | null {
  const action = other?.op?.action || legacyContent?.trim() || ''
  const params = { ...other?.op?.params }
  if (action.startsWith('agent.')) {
    const failed = action === 'agent.operation_failed'
    const operation = failed ? String(params.operation ?? '') : action
    const operator = other?.admin_info
    const details = other?.audit_info?.agent
    let text = t('Management operation')
    if (
      operation.startsWith('agent.') &&
      Object.hasOwn(AUDIT_TEMPLATES, operation)
    ) {
      text = t(AUDIT_TEMPLATES[operation], params)
    }
    if (operation === 'agent.user_group_saved') {
      if (params.create === true) text = t('Create user group')
      if (params.create === false) text = t('Updated reseller user group')
    }
    if (operation === 'agent.wallet_adjusted') {
      if (params.mode === 'add') text = t('Increased reseller quota')
      if (params.mode === 'subtract') text = t('Decreased reseller quota')
    }
    if (
      operation === 'agent.customer_pricing_updated' &&
      details?.replace_rates &&
      details.rates &&
      !Object.keys(details.rates).length
    )
      text = t('Use group pricing')
    if (failed) text = `${t('Failed')} · ${text}`
    if (typeof details?.amount === 'number')
      text += ` · ${formatLogQuota(Math.abs(details.amount))}`
    if (details?.user_group != null)
      text += ` · ${details.group_name || details.user_group || t('Default')}`
    if (operator?.admin_role === ROLE.AGENT && operator.admin_username)
      return `${t('Reseller')} ${operator.admin_username} · ${text}`
    return text
  }
  if (
    (action === 'user.manage' || action === 'channel.multi_key_manage') &&
    typeof params.action === 'string'
  ) {
    params.action = Object.hasOwn(AUDIT_PARAMETER_LABELS, params.action)
      ? t(AUDIT_PARAMETER_LABELS[params.action])
      : t('Management operation')
  }
  if (action === 'login' && typeof params.method === 'string')
    params.method = auditLoginMethod(params.method, t)
  if (action === 'user.create' && typeof params.role === 'number')
    params.role = t(getRoleLabelKey(params.role))
  if (params.id == null) {
    if (action === 'user.update') return t('Updated user {{username}}', params)
    if (action === 'user.delete') return t('Deleted user {{username}}', params)
    if (action === 'user.manage')
      return t('Performed {{action}} on user {{username}}', params)
  }
  if (Object.hasOwn(AUDIT_TEMPLATES, action))
    return t(AUDIT_TEMPLATES[action], params)
  return other?.op?.action ||
    /^[a-z_][a-z0-9_]*(\.[a-z_][a-z0-9_]*)+$/.test(action)
    ? t('Management operation')
    : null
}
