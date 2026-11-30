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
import * as z from 'zod'

import type { ModelPricingPluginVariant } from '@/features/model-pricing/api'
import { compileBillingExpression } from '@/features/pricing/lib/billing-expression/parser'
import { usesChatQuantities } from '@/features/pricing/lib/plugin-pricing'
import type { BillingUsageSchema } from '@/features/pricing/types'

export const createModelPricingSchema = (t: (key: string) => string) =>
  z.object({
    name: z.string().min(1, t('Model name is required')),
  })

export type ModelPricingFormValues = z.infer<
  ReturnType<typeof createModelPricingSchema>
>

export type ModelRatioData = {
  pluginBillingExpr?: Record<string, string>
  name: string
  billingExpr?: string
  requestRuleExpr?: string
}

export function usesTaskModelPricing(
  data: ModelRatioData | null | undefined,
  schema: BillingUsageSchema | undefined,
  variants: ModelPricingPluginVariant[] = []
): boolean {
  const compiled = compileBillingExpression(data?.billingExpr ?? '')
  if (compiled.status === 'ready' && compiled.functions.has('u')) return true
  if (!schema) return false
  if (!data?.billingExpr?.trim()) return true
  // fixed() and chat request quantities are ordinary prices: they never price
  // a task.
  if (
    compiled.status === 'ready' &&
    (compiled.functions.has('fixed') || usesChatQuantities(compiled.variables))
  ) {
    return false
  }
  const active = variants.filter((variant) => !variant.stale)
  return (
    active.length === 0 ||
    active.some(
      (variant) =>
        !Object.hasOwn(data.pluginBillingExpr ?? {}, variant.plugin_key)
    )
  )
}
