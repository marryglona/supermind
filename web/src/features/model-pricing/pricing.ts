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
import { t } from 'i18next'

import { combineBillingExpr } from '@/features/pricing/lib/billing-expr'
import { splitPluginBillingExprKey } from '@/features/pricing/lib/plugin-pricing'
import type { PricingModel } from '@/features/pricing/types'
import {
  usesTaskModelPricing,
  type ModelRatioData,
} from '@/features/system-settings/models/model-pricing-core'
import {
  buildModelRow,
  buildModelSnapshots,
  type ModelPricingSnapshot,
  type ModelRow,
} from '@/features/system-settings/models/model-pricing-snapshots'

import type { ModelPricingEntry } from './api'

export const PRICING_KEYS = [
  'billing_setting.billing_mode',
  'billing_setting.billing_expr',
  'billing_setting.plugin_billing_expr',
] as const
export type PricingKey = (typeof PRICING_KEYS)[number]
export type PricingValues = {
  'billing_setting.billing_mode'?: string
  'billing_setting.billing_expr'?: string
  'billing_setting.plugin_billing_expr'?: Record<string, string>
}
export type PricingOptions = Record<PricingKey, string>

export function modelPricingDisplay(
  entry: Pick<ModelPricingEntry, 'model_name' | 'effective' | 'usage_schema'> &
    Partial<Pick<ModelPricingEntry, 'plugin_variants'>>
): PricingModel {
  const values = entry.effective
  return {
    id: 0,
    model_name: entry.model_name,
    enable_groups: [],
    billing_mode: values['billing_setting.billing_mode'],
    billing_expr: values['billing_setting.billing_expr'],
    billing_usage_schema: usesTaskModelPricing(
      pricingRow(entry.model_name, values),
      entry.usage_schema,
      entry.plugin_variants
    )
      ? entry.usage_schema
      : undefined,
  }
}

export function pricingOptions(
  values: Record<string, string | boolean>
): PricingOptions {
  return Object.fromEntries(
    PRICING_KEYS.map((key) => {
      // Form values also carry the raw option keys; the form field is the draft.
      let value = values[key]
      if (key === 'billing_setting.billing_mode') {
        value = values.BillingMode ?? value
      }
      if (key === 'billing_setting.billing_expr') {
        value = values.BillingExpr ?? value
      }
      if (key === 'billing_setting.plugin_billing_expr') {
        value = values.PluginBillingExpr ?? value
      }
      return [key, typeof value === 'string' ? value : '{}']
    })
  ) as PricingOptions
}

export function pricingRows(options: PricingOptions): ModelPricingSnapshot[] {
  return buildModelSnapshots({
    billingMode: options['billing_setting.billing_mode'],
    billingExpr: options['billing_setting.billing_expr'],
    pluginBillingExpr: options['billing_setting.plugin_billing_expr'],
  })
}

/** Models whose draft price differs from the saved one. */
export function buildPriceChangeRows(
  saved: PricingOptions,
  draft: PricingOptions
): ModelRow[] {
  const savedByName = new Map(pricingRows(saved).map((row) => [row.name, row]))
  const draftByName = new Map(pricingRows(draft).map((row) => [row.name, row]))
  return [...new Set([...savedByName.keys(), ...draftByName.keys()])]
    .map((name) =>
      buildModelRow(name, savedByName.get(name), draftByName.get(name))
    )
    .filter((row) => row.isDraftChanged)
    .sort((a, b) => a.name.localeCompare(b.name))
}

export function pricingRow(
  name: string,
  values: PricingValues
): ModelRatioData {
  const options = Object.fromEntries(
    PRICING_KEYS.map((key) => {
      if (key === 'billing_setting.plugin_billing_expr') {
        return [
          key,
          JSON.stringify(
            Object.fromEntries(
              Object.entries(values[key] ?? {}).map(([plugin, expression]) => [
                `${plugin}::${name}`,
                expression,
              ])
            )
          ),
        ]
      }
      return [
        key,
        JSON.stringify(
          values[key] === undefined ? {} : { [name]: values[key] }
        ),
      ]
    })
  ) as PricingOptions
  const row = pricingRows(options).find((entry) => entry.name === name)
  return {
    ...row,
    name,
    pluginBillingExpr: values['billing_setting.plugin_billing_expr'],
  }
}

export function pricingFromDraft(data: ModelRatioData): PricingValues {
  return {
    ...(data.pluginBillingExpr === undefined
      ? {}
      : { 'billing_setting.plugin_billing_expr': data.pluginBillingExpr }),
    'billing_setting.billing_mode': 'tiered_expr',
    'billing_setting.billing_expr': combineBillingExpr(
      data.billingExpr || '',
      data.requestRuleExpr || ''
    ),
  }
}

export function applyPricingDraft(
  options: PricingOptions,
  data: ModelRatioData,
  names: string[] = [data.name]
): PricingOptions {
  const values = pricingFromDraft(data)
  if (names.length === 1 && names[0] === data.name) {
    return applyPricingValues(options, values, names)
  }
  // Provider bindings belong to each model. Copy only the shared model price
  // to other models, while still committing the source provider draft.
  const copied = { ...values }
  delete copied['billing_setting.plugin_billing_expr']
  const next = applyPricingValues(options, copied, names)
  return names.includes(data.name)
    ? applyPricingValues(next, values, [data.name])
    : next
}

function applyPricingValues(
  options: PricingOptions,
  values: PricingValues,
  names: string[]
): PricingOptions {
  return Object.fromEntries(
    PRICING_KEYS.map((key) => {
      const map = JSON.parse(options[key] ?? '{}') as Record<string, string>
      if (key === 'billing_setting.plugin_billing_expr') {
        // Model-only imports and batch copies retain each target's provider prices.
        const expressions = values[key]
        if (expressions === undefined) return [key, JSON.stringify(map)]
        for (const name of names) {
          for (const variant of Object.keys(map)) {
            if (splitPluginBillingExprKey(variant)?.[1] === name) {
              delete map[variant]
            }
          }
          for (const [plugin, expression] of Object.entries(expressions)) {
            map[`${plugin}::${name}`] = expression
          }
        }
        return [key, JSON.stringify(map)]
      }
      const value = values[key]
      for (const name of names) {
        delete map[name]
        if (value !== undefined) {
          Object.defineProperty(map, name, {
            value,
            enumerable: true,
            writable: true,
            configurable: true,
          })
        }
      }
      return [key, JSON.stringify(map)]
    })
  ) as PricingOptions
}

export function pricingValuesByModel(
  options: PricingOptions
): Map<string, PricingValues> {
  const models = new Map<string, PricingValues>()
  for (const key of PRICING_KEYS) {
    const map: unknown = JSON.parse(options[key] ?? '{}')
    if (map === null || typeof map !== 'object' || Array.isArray(map)) {
      throw new Error(t('Pricing must be a JSON object'))
    }
    for (const [name, value] of Object.entries(map)) {
      if (typeof value !== 'string') {
        throw new Error(t('Invalid pricing value'))
      }
      if (key === 'billing_setting.plugin_billing_expr') {
        const parts = splitPluginBillingExprKey(name)
        if (!parts) throw new Error(t('Invalid pricing value'))
        const [plugin, modelName] = parts
        const model = models.get(modelName) ?? {}
        model[key] = { ...model[key], [plugin]: value }
        models.set(modelName, model)
        continue
      }
      const model = models.get(name) ?? {}
      model[key] = value
      models.set(name, model)
    }
  }
  return models
}

export function applyPriceSyncSelections(
  options: PricingOptions,
  selections: Record<string, { billing_mode?: string; billing_expr?: string }>
): PricingOptions {
  let result = options
  for (const [name, fields] of Object.entries(selections)) {
    const expression = fields.billing_expr?.trim()
    if (!expression) throw new Error(t('Invalid pricing value'))
    // Sync is a literal import. The editor may normalize request-rule
    // parentheses, which would otherwise produce another upstream diff.
    result = applyPricingValues(
      result,
      {
        'billing_setting.billing_mode': 'tiered_expr',
        'billing_setting.billing_expr': fields.billing_expr,
      },
      [name]
    )
  }
  return result
}
