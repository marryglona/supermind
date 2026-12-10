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

import { ConsumptionDistributionChart } from '../consumption-distribution-chart'
import { ModelCharts } from '../model-charts'

vi.mock('@/lib/vchart', () => ({
  VChart: () => <canvas />,
  ThemeManager: { registerTheme: vi.fn(), setCurrentTheme: vi.fn() },
}))

it.each([ModelCharts, ConsumptionDistributionChart])(
  'distinguishes a pending request from an empty series and hides pending totals',
  async (Chart) => {
    const view = render(<Chart data={[]} loading />)
    expect(screen.getByRole('status')).toHaveTextContent('Loading...')
    expect(screen.queryByText(/Total:/)).not.toBeInTheDocument()
    view.rerender(<Chart data={[]} loading={false} />)
    expect(await screen.findByText('No data available')).toBeVisible()
    expect(screen.queryByText('Loading...')).not.toBeInTheDocument()
  }
)

it.each([
  { Chart: ConsumptionDistributionChart, panel: 'Spend by model' },
  { Chart: ModelCharts, panel: 'Model Call Analytics' },
])(
  'lets the $panel chart types wrap instead of overflowing a narrow panel',
  ({ Chart, panel }) => {
    render(<Chart data={[]} loading={false} />)
    const tabs = screen.getByRole('tablist', { name: panel })

    expect(tabs).toHaveClass('max-w-full', 'flex-wrap')
    expect(tabs.closest('[data-slot="tabs"]')).toHaveClass('max-w-full')
  }
)

it('names the model call charts by their type with an icon, as the spend panel beside it does', () => {
  render(<ModelCharts data={[]} loading={false} />)
  const tabs = screen.getAllByRole('tab')

  // The panel title already says "model calls"; a tab that repeats it does
  // not fit beside the title in a half-width panel and drops under it.
  expect(tabs.map((tab) => tab.textContent)).toEqual([
    'Trend',
    'Share',
    'Ranking',
  ])
  for (const tab of tabs) {
    expect(tab.querySelector('svg[aria-hidden="true"]')).not.toBeNull()
  }
})
