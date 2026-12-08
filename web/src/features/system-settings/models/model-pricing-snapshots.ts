/*
Copyright (C) 2023-2026 SuperMind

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

*/
import { splitBillingExprAndRequestRules } from '@/features/pricing/lib/billing-expr'
import { splitPluginBillingExprKey } from '@/features/pricing/lib/plugin-pricing'

import { safeJsonParse } from '../utils/json-parser'

export type ModelPricingSnapshotInput = {
  billingMode: string
  billingExpr: string
  pluginBillingExpr?: string
}

export type ModelPricingSnapshot = {
  pluginBillingExpr?: Record<string, string>
  name: string
  billingExpr?: string
  requestRuleExpr?: string
}

export type ModelRow = ModelPricingSnapshot & {
  saved?: ModelPricingSnapshot
  draft?: ModelPricingSnapshot
  isDraftChanged: boolean
  isDraftDeleted: boolean
  isDraftNew: boolean
}

export const isBasePricingUnset = (snapshot?: ModelPricingSnapshot) =>
  !snapshot?.billingExpr

export const getPriceSummary = (
  row: ModelPricingSnapshot,
  t: (key: string, options?: Record<string, unknown>) => string
) => {
  if (!row.billingExpr) return t('Unset price')
  const tierCount = (row.billingExpr.match(/tier\(/g) || []).length
  if (tierCount > 0) {
    return t('Price tiers: {{count}}', { count: tierCount })
  }
  return t('Expression pricing')
}

export const getPriceDetail = (
  row: ModelPricingSnapshot,
  t: (key: string) => string
) => {
  if (!row.billingExpr) return ''
  return row.requestRuleExpr
    ? t('Includes request rules')
    : t('Expression based')
}

export const buildModelSnapshots = ({
  billingMode,
  billingExpr,
  pluginBillingExpr = '{}',
}: ModelPricingSnapshotInput): ModelPricingSnapshot[] => {
  const billingModeMap = safeJsonParse<Record<string, string>>(billingMode, {
    fallback: {},
    context: 'billing mode',
  })
  const billingExprMap = safeJsonParse<Record<string, string>>(billingExpr, {
    fallback: {},
    context: 'billing expression',
  })
  const pluginExprMap = safeJsonParse<Record<string, string>>(
    pluginBillingExpr,
    { fallback: {}, context: 'plugin billing expressions' }
  )
  const pluginExpressionsByModel = new Map<string, Record<string, string>>()
  for (const [key, expression] of Object.entries(pluginExprMap)) {
    const parts = splitPluginBillingExprKey(key)
    if (!parts) continue
    const [plugin, model] = parts
    pluginExpressionsByModel.set(model, {
      ...pluginExpressionsByModel.get(model),
      [plugin]: expression,
    })
  }

  const modelNames = new Set([
    ...pluginExpressionsByModel.keys(),
    ...Object.keys(billingModeMap),
    ...Object.keys(billingExprMap),
  ])

  return [...modelNames].map((name) => {
    const fullExpr =
      billingModeMap[name] === 'tiered_expr' ? billingExprMap[name] || '' : ''
    const { billingExpr: pureExpr, requestRuleExpr } =
      splitBillingExprAndRequestRules(fullExpr)
    return {
      name,
      pluginBillingExpr: pluginExpressionsByModel.get(name),
      billingExpr: pureExpr,
      requestRuleExpr,
    }
  })
}

export const getSnapshotSignature = (snapshot?: ModelPricingSnapshot) => {
  if (!snapshot) return ''
  return JSON.stringify({
    billingExpr: snapshot.billingExpr || '',
    requestRuleExpr: snapshot.requestRuleExpr || '',
    pluginBillingExpr: Object.entries(snapshot.pluginBillingExpr ?? {}).sort(
      ([a], [b]) => a.localeCompare(b)
    ),
  })
}

/** One model's saved price next to its draft; the saved price is shown first. */
export const buildModelRow = (
  name: string,
  saved?: ModelPricingSnapshot,
  draft?: ModelPricingSnapshot
): ModelRow => ({
  ...(saved ?? draft ?? { name }),
  saved,
  draft,
  isDraftChanged: getSnapshotSignature(saved) !== getSnapshotSignature(draft),
  isDraftDeleted: Boolean(saved && !draft),
  isDraftNew: Boolean(!saved && draft),
})

export type PriceChangeKind = 'added' | 'modified' | 'deleted'

export const getPriceChangeKind = (row: ModelRow): PriceChangeKind | null => {
  if (row.isDraftDeleted) return 'deleted'
  if (row.isDraftNew) return 'added'
  if (row.isDraftChanged) return 'modified'
  return null
}
