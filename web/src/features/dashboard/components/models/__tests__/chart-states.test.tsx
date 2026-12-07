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

vi.mock('@visactor/react-vchart', () => ({ VChart: () => <canvas /> }))
vi.mock('@visactor/vchart', () => ({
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

it('lets the distribution chart types wrap instead of overflowing a narrow panel', () => {
  render(<ConsumptionDistributionChart data={[]} loading={false} />)
  const tabs = screen.getByRole('tablist', { name: 'Quota Distribution' })

  expect(tabs).toHaveClass('max-w-full', 'flex-wrap')
  expect(tabs.closest('[data-slot="tabs"]')).toHaveClass('max-w-full')
})
