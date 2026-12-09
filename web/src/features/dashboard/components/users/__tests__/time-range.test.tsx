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
import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, expect, it, vi } from 'vitest'

import { api } from '@/lib/api'

import { UserCharts } from '../user-charts'

vi.mock('@visactor/react-vchart', () => ({ VChart: () => <canvas /> }))
vi.mock('@visactor/vchart', () => ({
  ThemeManager: { registerTheme: vi.fn(), setCurrentTheme: vi.fn() },
}))

let client: QueryClient | undefined

afterEach(() => {
  client?.clear()
  localStorage.clear()
  vi.restoreAllMocks()
})

function renderUserCharts(onFiltersChange = vi.fn()): ReturnType<typeof vi.fn> {
  vi.spyOn(api, 'get').mockResolvedValue({ data: { success: true, data: [] } })
  client = new QueryClient()
  render(
    <QueryClientProvider client={client}>
      <UserCharts
        filters={{ selectedRange: 7, topUserLimit: 5, timeGranularity: 'day' }}
        onFiltersChange={onFiltersChange}
      />
    </QueryClientProvider>
  )
  return onFiltersChange
}

it('names the periods as the overview and the logs do', () => {
  renderUserCharts()

  const ranges = screen.getByRole('tablist', { name: 'Time range' })
  expect(
    within(ranges)
      .getAllByRole('tab')
      .map((tab) => tab.textContent)
  ).toEqual(['24 hours', '7 days', '14 days', '30 days'])
})

it('looks back 30 days when the user counts by week', async () => {
  const user = userEvent.setup()
  const onFiltersChange = renderUserCharts()

  await user.click(screen.getByRole('tab', { name: 'Week' }))

  expect(onFiltersChange).toHaveBeenCalledWith(
    expect.objectContaining({ timeGranularity: 'week', selectedRange: 30 })
  )
})
