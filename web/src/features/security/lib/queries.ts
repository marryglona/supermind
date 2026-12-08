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
import i18next from 'i18next'

import { getLoginSessions, getUserProfile } from '@/features/profile/api'
import { createServerError } from '@/lib/server-error-message'

import { get2FAStatus, getAccessTokenCatalog, listAccessTokens } from '../api'

// The security page starts every read at once and shows its panels when the
// first answers are in (see `Security`); the panels read the same entries.
// The keys carry the user, and the cache is cleared on every session change.

export function securityProfileQueryOptions(userId: number | undefined) {
  return queryOptions({
    queryKey: ['security', 'profile', userId],
    queryFn: async () => {
      const response = await getUserProfile()
      if (!response.success || !response.data) {
        throw createServerError(response, i18next.t('Failed to load profile'))
      }
      return response.data
    },
    // The page offers its own retry and never opens the 500 page for it.
    retry: false,
    meta: { redirectOn500: false },
  })
}

export const loginSessionsQueryOptions = queryOptions({
  queryKey: ['profile', 'login-sessions'],
  queryFn: async () => {
    const response = await getLoginSessions()
    if (!response.success) {
      throw createServerError(
        response,
        i18next.t('Failed to load login sessions')
      )
    }
    return response.data ?? []
  },
})

export function accessTokenListQueryOptions(userId: number | undefined) {
  return queryOptions({
    queryKey: ['security', 'access-tokens', 'list', userId],
    queryFn: listAccessTokens,
    retry: false,
  })
}

export function accessTokenCatalogQueryOptions(userId: number | undefined) {
  return queryOptions({
    queryKey: ['security', 'access-tokens', 'catalog', userId],
    queryFn: getAccessTokenCatalog,
    retry: false,
  })
}

export function twoFAStatusQueryOptions(userId: number | undefined) {
  return queryOptions({
    queryKey: ['security', 'two-fa', userId],
    queryFn: get2FAStatus,
    // The card shows the failure with its own retry button.
    retry: false,
    meta: { errorToast: false, redirectOn500: false },
  })
}
