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
import {
  onlineManager,
  QueryClient,
  QueryClientProvider,
} from '@tanstack/react-query'
import { act, render, screen, waitFor } from '@testing-library/react'
import { ThemeManager } from '@visactor/vchart'
import { expect, it, vi } from 'vitest'

import { api } from '@/lib/api'

import { UserCharts } from '../user-charts'

vi.mock('@visactor/react-vchart', () => ({ VChart: () => <canvas /> }))
vi.mock('@visactor/vchart', () => ({
  ThemeManager: { registerTheme: vi.fn(), setCurrentTheme: vi.fn() },
}))

it('keeps both charts loading while the first request is paused and shows empty results after reconnect', async () => {
  vi.spyOn(api, 'get').mockResolvedValue({ data: { success: true, data: [] } })
  const client = new QueryClient()
  onlineManager.setOnline(false)
  try {
    render(
      <QueryClientProvider client={client}>
        <UserCharts
          filters={{
            selectedRange: 7,
            topUserLimit: 5,
            timeGranularity: 'day',
          }}
          onFiltersChange={vi.fn()}
        />
      </QueryClientProvider>
    )
    await waitFor(() => expect(ThemeManager.setCurrentTheme).toHaveBeenCalled())
    expect(screen.getAllByText('Loading...')).toHaveLength(2)
    act(() => onlineManager.setOnline(true))
    expect(await screen.findAllByText('No data available')).toHaveLength(2)
  } finally {
    client.clear()
    onlineManager.setOnline(true)
  }
})
