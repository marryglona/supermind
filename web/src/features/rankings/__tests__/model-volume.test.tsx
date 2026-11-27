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
import { expect, it, vi } from 'vitest'

import { ModelsSection } from '../components/models-section'

vi.mock('@visactor/react-vchart', () => ({ VChart: () => null }))
vi.mock('@visactor/vchart', () => ({
  ThemeManager: { setCurrentTheme: vi.fn() },
}))

it('includes volume grouped under Others even when the leaderboard is capped', () => {
  render(
    <ModelsSection
      period='week'
      rows={[]}
      history={{
        buckets: 0,
        points: [],
        models: [
          { name: 'alpha', vendor: 'A', total: 100 },
          { name: 'Others', vendor: 'Various', total: 17 },
        ],
      }}
    />
  )
  expect(screen.getByText('117')).toBeVisible()
  expect(screen.getByText('No history data available')).toBeVisible()
  expect(
    screen.queryByText('Weekly token usage by model across the past few weeks')
  ).not.toBeInTheDocument()
})
