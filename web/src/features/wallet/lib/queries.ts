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
import { queryOptions } from '@tanstack/react-query'

import {
  getPublicPlans,
  getSelfSubscriptionFull,
} from '@/features/subscriptions/api'
import { getSelf } from '@/lib/api'
import { requireServerSuccess } from '@/lib/server-error-message'

import { getAffiliateCode } from '../api'
import type { UserWalletData } from '../types'

// The wallet page starts every read at once and shows its cards when the
// first answers are in (see `Wallet`); the cards read the same cache entries.
// A failed read shows a toast and leaves its card in its fallback state
// rather than opening the 500 page.

export const walletUserQueryOptions = queryOptions({
  queryKey: ['wallet', 'user'],
  queryFn: async (): Promise<UserWalletData | null> =>
    (requireServerSuccess(await getSelf()).data as UserWalletData) ?? null,
  // Every request spends the balance: read it again on each visit.
  staleTime: 0,
  meta: { redirectOn500: false },
})

export const subscriptionPlansQueryOptions = queryOptions({
  queryKey: ['wallet', 'subscription-plans'],
  queryFn: async () => requireServerSuccess(await getPublicPlans()).data ?? [],
  meta: { redirectOn500: false },
})

export const selfSubscriptionQueryOptions = queryOptions({
  queryKey: ['wallet', 'subscription-self'],
  queryFn: async () =>
    requireServerSuccess(await getSelfSubscriptionFull()).data ?? null,
  meta: { redirectOn500: false },
})

export const affiliateCodeQueryOptions = queryOptions({
  queryKey: ['wallet', 'affiliate-code'],
  queryFn: async () =>
    requireServerSuccess(await getAffiliateCode()).data ?? '',
  meta: { redirectOn500: false },
})
