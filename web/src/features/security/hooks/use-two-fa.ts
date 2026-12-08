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
import { useQuery } from '@tanstack/react-query'
import { useCallback } from 'react'

import type { TwoFAStatus } from '@/features/profile/types'
import { AuthOperationError } from '@/lib/secure-verification'
import { useAuthStore } from '@/stores/auth-store'

import { twoFAStatusQueryOptions } from '../lib/queries'

// ============================================================================
// Two-FA Hook
// ============================================================================

const DEFAULT_STATUS: TwoFAStatus = {
  enabled: false,
  locked: false,
  backup_codes_remaining: 0,
}

export function useTwoFA() {
  const userId = useAuthStore((state) => state.auth.user?.id)
  const query = useQuery(twoFAStatusQueryOptions(userId))
  const refetchQuery = query.refetch
  // A refresh keeps the current status on screen until the new one arrives.
  const refetch = useCallback(async () => {
    await refetchQuery()
  }, [refetchQuery])

  return {
    status: query.data ?? DEFAULT_STATUS,
    loading: query.isPending,
    error: query.isError
      ? AuthOperationError.from(query.error).message
      : undefined,
    refetch,
  }
}
