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
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { renderHook, waitFor } from '@testing-library/react'
import type { ReactNode } from 'react'
import { afterEach, expect, it, vi } from 'vitest'

import { api } from '@/lib/api'

import { useRankings } from '../hooks/use-rankings'
import type { RankingPeriod } from '../types'

afterEach(() => {
  vi.restoreAllMocks()
})

it('keeps the previous period on screen while the next one loads', async () => {
  const weekSnapshot = { period: 'week' }
  vi.spyOn(api, 'get')
    .mockResolvedValueOnce({ data: { success: true, data: weekSnapshot } })
    .mockReturnValueOnce(new Promise(() => undefined))
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  const { result, rerender } = renderHook(
    (props: { period: RankingPeriod }) => useRankings(props.period),
    {
      initialProps: { period: 'week' },
      wrapper: (props: { children: ReactNode }) => (
        <QueryClientProvider client={client}>
          {props.children}
        </QueryClientProvider>
      ),
    }
  )
  await waitFor(() => expect(result.current.data?.data).toEqual(weekSnapshot))

  rerender({ period: 'month' })

  expect(api.get).toHaveBeenCalledTimes(2)
  expect(result.current.isLoading).toBe(false)
  expect(result.current.data?.data).toEqual(weekSnapshot)
})
