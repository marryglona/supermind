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

import { getSelf } from '@/lib/api'
import { requireServerSuccess } from '@/lib/server-error-message'
import { useAuthStore } from '@/stores/auth-store'

/**
 * The signed-in user as the server has it now. The user in the auth store is
 * a snapshot from sign-in, so balances and counters read from here. Every
 * caller shares one cache entry: a page that refetches also refreshes the
 * balance in the sidebar.
 */
export function useSelfQuery(options: { staleTime: number }) {
  const userId = useAuthStore((state) => state.auth.user?.id)
  return useQuery({
    queryKey: ['user', 'self', userId],
    queryFn: async () => requireServerSuccess(await getSelf()).data,
    staleTime: options.staleTime,
    enabled: userId != null,
  })
}

export const SELF_QUERY_KEY = ['user', 'self'] as const
