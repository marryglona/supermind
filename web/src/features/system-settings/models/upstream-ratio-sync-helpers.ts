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
import i18next from 'i18next'
import { createContext, useContext } from 'react'

import {
  formatPricingAmount,
  USD_PRICING_CURRENCY,
  type PricingCurrency,
} from '@/features/model-pricing/currency'
import {
  BILLING_PRICING_VARS,
  parseTiersFromExpr,
  splitBillingExprAndRequestRules,
} from '@/features/pricing/lib/billing-expr'
import { formatBillingCondition } from '@/features/pricing/lib/billing-expression/condition-display'
import { compileBillingExpression } from '@/features/pricing/lib/billing-expression/parser'
import { toIntlLocale } from '@/i18n/languages'

import type { PricingSyncValues } from '../types'
import { MODELS_DEV_PRESET_ID, MODELS_DEV_PRESET_NAME } from './constants'
import type {
  PriceAdjustment,
  AdjustedSyncPrice,
} from './upstream-price-adjustment'

export type PricingSourceSelection = { model: string; source: string }
export type PricingSourceSelections = Record<string, string>

export function getUpstreamDisplayName(
  sourceName: string,
  t: (key: string) => string
): string {
  if (
    sourceName === MODELS_DEV_PRESET_NAME ||
    sourceName === `${MODELS_DEV_PRESET_NAME}(${MODELS_DEV_PRESET_ID})`
  ) {
    return t('models.dev pricing preset')
  }
  return sourceName
}

export function getSyncExpression(values?: PricingSyncValues): string {
  return values?.billing_mode === 'tiered_expr' &&
    typeof values.billing_expr === 'string'
    ? values.billing_expr.trim()
    : ''
}

export function sameSyncPrice(
  left: PricingSyncValues,
  right: PricingSyncValues
): boolean {
  const fields = new Set([...Object.keys(left), ...Object.keys(right)])
  for (const field of fields) {
    const a = left[field as keyof PricingSyncValues]
    const b = right[field as keyof PricingSyncValues]
    if (typeof a === 'number' && typeof b === 'number') {
      if (Math.abs(a - b) >= 1e-9) return false
    } else if (a !== b) return false
  }
  return true
}

function formatSyncPriceAmount(
  value: number,
  currency: PricingCurrency
): string {
  const formatted = formatPricingAmount(value, currency)
  const amount = value * currency.exchangeRate
  if (amount > 0 && formatted === `${currency.symbol}0`) {
    return `${currency.symbol}${amount}`
  }
  return formatted
}

export function getSyncExpressionPricing(
  expression: string,
  t: (key: string) => string,
  currency = USD_PRICING_CURRENCY
) {
  if (compileBillingExpression(expression).status !== 'ready') return null
  const { billingExpr, requestRuleExpr } =
    splitBillingExprAndRequestRules(expression)
  const tiers = parseTiersFromExpr(billingExpr)
  // Sync metrics quote prices per million tokens, including the currency preview.
  if (
    tiers.length === 0 ||
    tiers.some((tier) => tier.billingUnit === 'request' || tier.imageCount)
  ) {
    return null
  }
  const conditionLabels = {
    p: t('Input tokens'),
    c: t('Output tokens'),
    len: t('Full input length'),
  }
  const locale = toIntlLocale(i18next.resolvedLanguage || i18next.language)
  return {
    requestRuleExpr,
    tiers: tiers.map((tier) => ({
      label: tier.label,
      condition: tier.conditionText
        ? (formatBillingCondition(tier.conditionText, t, locale) ??
          t(tier.conditionText))
        : tier.conditions
            .map(
              (condition) =>
                `${conditionLabels[condition.var]} ${condition.op} ${condition.value.toLocaleString(locale)}`
            )
            .join(' ∧ '),
      lines: BILLING_PRICING_VARS.flatMap((variable) => {
        const price = variable.field && tier[variable.field]
        if (typeof price !== 'number') return []
        return [
          {
            label: t(variable.shortLabel),
            value: formatSyncPriceAmount(price, currency),
          },
        ]
      }),
    })),
  }
}

export function describeSyncPrice(
  values: PricingSyncValues,
  t: (key: string) => string,
  currency = USD_PRICING_CURRENCY
): string {
  const expression = getSyncExpression(values)
  if (!expression) return t('Unset price')
  const parsed = getSyncExpressionPricing(expression, t, currency)
  if (!parsed) return `${t('Expression pricing')}\n${expression}`
  return [
    t('Expression pricing'),
    `${currency.label} / ${t('1M token')}`,
    ...parsed.tiers.flatMap((tier) => [
      ...(parsed.tiers.length > 1
        ? [tier.condition || tier.label || t('Default')]
        : []),
      ...tier.lines.map((line) => `${line.label}: ${line.value}`),
    ]),
    ...(parsed.requestRuleExpr
      ? [`${t('Includes request rules')}: ${parsed.requestRuleExpr}`]
      : []),
  ].join('\n')
}

export type SyncPriceSelectionContext = {
  bulkStates: Record<
    string,
    { selections: PricingSourceSelection[]; selectedModels: string[] }
  >
  selectedSources: PricingSourceSelections
  adjustments: Record<string, PriceAdjustment>
  adjustedPrices: Record<string, AdjustedSyncPrice>
  currency: PricingCurrency | null
  showUnchanged: boolean
  onAdjustPrices?: (models: string[], mode: PriceAdjustment) => void
  isDisabled: boolean
  onSelectPrices: (selections: PricingSourceSelection[]) => void
  onUnselectPrices: (models: string[]) => void
}
export const SyncPriceContext = createContext<SyncPriceSelectionContext | null>(
  null
)
export function useSyncPriceSelection() {
  const context = useContext(SyncPriceContext)
  if (!context) throw new Error('Sync price selection provider is required')
  return context
}
