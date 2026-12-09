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
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { useState } from 'react'
import { afterAll, beforeAll, expect, it, vi } from 'vitest'

import {
  DEFAULT_DASHBOARD_CHART_PREFERENCES,
  EMPTY_DASHBOARD_FILTERS,
} from '../../../constants'
import type { DashboardFilters } from '../../../types'
import { ModelsFilter } from '../models-filter-dialog'

const DAY_MS = 86_400_000

// jsdom has no Web Animations API; the dialog's scroll area asks for it.
const originalGetAnimations = Object.getOwnPropertyDescriptor(
  HTMLElement.prototype,
  'getAnimations'
)

beforeAll(() => {
  Object.defineProperty(HTMLElement.prototype, 'getAnimations', {
    configurable: true,
    value: () => [],
  })
})

afterAll(() => {
  if (originalGetAnimations) {
    Object.defineProperty(
      HTMLElement.prototype,
      'getAnimations',
      originalGetAnimations
    )
  } else {
    Reflect.deleteProperty(HTMLElement.prototype, 'getAnimations')
  }
})

function FilterHarness(props: {
  onFilterChange: (filters: DashboardFilters) => void
}) {
  const [filters, setFilters] = useState<DashboardFilters>(
    EMPTY_DASHBOARD_FILTERS
  )
  return (
    <ModelsFilter
      preferences={DEFAULT_DASHBOARD_CHART_PREFERENCES}
      currentFilters={filters}
      onFilterChange={(next) => {
        setFilters(next)
        props.onFilterChange(next)
      }}
      onReset={vi.fn()}
    />
  )
}

it('counts the 30-day quick range by week and keeps it selected on reopen', async () => {
  const user = userEvent.setup()
  const onFilterChange = vi.fn()
  render(<FilterHarness onFilterChange={onFilterChange} />)

  await user.click(screen.getByRole('button', { name: 'Filter' }))
  await user.click(screen.getByRole('button', { name: '30 days' }))
  await user.click(screen.getByRole('button', { name: 'Apply Filters' }))

  const applied = onFilterChange.mock.lastCall?.[0] as DashboardFilters
  const start = applied.start_timestamp?.getTime() ?? Number.NaN
  const end = applied.end_timestamp?.getTime() ?? Number.NaN
  expect(applied.time_granularity).toBe('week')
  expect(Math.round((end - start) / DAY_MS)).toBe(30)

  await user.click(screen.getByRole('button', { name: 'Filter' }))
  expect(
    screen.getByRole('button', { name: '30 days', pressed: true })
  ).toBeVisible()
})
