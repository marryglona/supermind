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
import { QUOTA_TYPES } from '../constants'
import type { PricingModel } from '../types'
import {
  getDynamicPricingTiers,
  hasDynamicRequestRules,
  hasTaskUsageSchema,
  isDynamicPricingModel,
} from './dynamic-price'
import { getModelQuotaType } from './filters'
import { withBasePricing } from './plugin-pricing'

export type BillingModeLabelKey =
  | 'Dynamic Pricing'
  | 'Token-based'
  | 'Per Request'
  | 'Task billing'
  | 'Unset price'

export function getBillingModeLabelKey(
  listedModel: PricingModel
): BillingModeLabelKey {
  const model = withBasePricing(listedModel)
  // Task-usage models badge as one business category; the metering unit
  // ($/1M token, $/credit, $/second) is already carried by the price line.
  if (hasTaskUsageSchema(model)) return 'Task billing'
  if (!isDynamicPricingModel(model)) return 'Unset price'
  // Every price is an expression, so Dynamic names only a price that changes
  // from one request to another: tiers by context length or time of day,
  // request rules, or an expression the console cannot read. A price that
  // stays the same is named by its unit, as the catalogue filter names it.
  if (
    getDynamicPricingTiers(model).length !== 1 ||
    hasDynamicRequestRules(model)
  ) {
    return 'Dynamic Pricing'
  }
  const quotaType = getModelQuotaType(model)
  if (quotaType === QUOTA_TYPES.TOKEN) return 'Token-based'
  if (quotaType === QUOTA_TYPES.REQUEST) return 'Per Request'
  return 'Dynamic Pricing'
}

// Token-based and Per Request name one price that every request pays, which
// the price lines already show in full.
export function isFixedPriceLabel(labelKey: BillingModeLabelKey): boolean {
  return labelKey === 'Token-based' || labelKey === 'Per Request'
}
