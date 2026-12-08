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
import { queryOptions, useQuery } from '@tanstack/react-query'

import { getSelf } from '@/lib/api'
import { requireServerSuccess } from '@/lib/server-error-message'
import { useAuthStore } from '@/stores/auth-store'

/**
 * The signed-in user as the server has it now. The user in the auth store is
 * a snapshot from sign-in, so balances and counters read from here. Every
 * reader shares this one cache entry (the sidebar, the overview, the wallet):
 * a page that refetches it also refreshes the balance in the sidebar. The
 * cache is cleared when the session changes, so the key needs no user id.
 * A failed read shows a toast and leaves the last balance on screen rather
 * than opening the 500 page from the sidebar.
 */
export const selfQueryOptions = queryOptions({
  queryKey: ['user', 'self'],
  queryFn: async () => requireServerSuccess(await getSelf()).data ?? null,
  meta: { redirectOn500: false },
})

export function useSelfQuery(options: { staleTime: number }) {
  const signedIn = useAuthStore((state) => state.auth.user != null)
  return useQuery({
    ...selfQueryOptions,
    staleTime: options.staleTime,
    enabled: signedIn,
  })
}
