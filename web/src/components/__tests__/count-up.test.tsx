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
import { beforeEach, describe, expect, it, vi } from 'vitest'

import { CountUp } from '../count-up'

const motion = vi.hoisted(() => ({ reduced: false }))

vi.mock('motion/react', async (importOriginal) => ({
  ...(await importOriginal<typeof import('motion/react')>()),
  useReducedMotion: () => motion.reduced,
}))

const formatUnits = (value: number) => `${value} units`

function renderMetric(value: number) {
  const view = render(
    <div data-testid='metric'>
      <CountUp value={value} format={formatUnits} />
    </div>
  )
  return {
    metric: screen.getByTestId('metric'),
    rerender: (next: number) =>
      view.rerender(
        <div data-testid='metric'>
          <CountUp value={next} format={formatUnits} />
        </div>
      ),
  }
}

beforeEach(() => {
  motion.reduced = false
})

describe('CountUp', () => {
  it('counts up from zero to the value while assistive technology reads the value', async () => {
    const { metric } = renderMetric(1200)

    expect(metric.querySelector('[aria-hidden="true"]')).toHaveTextContent(
      '0 units'
    )
    expect(screen.getByText('1200 units')).toHaveClass('sr-only')

    await vi.waitFor(() => expect(metric.textContent).toBe('1200 units'), {
      timeout: 3000,
    })
  })

  it('shows a value that arrives after the count as it is, without counting again', async () => {
    const { metric, rerender } = renderMetric(1200)
    await vi.waitFor(() => expect(metric.textContent).toBe('1200 units'), {
      timeout: 3000,
    })

    rerender(1350)

    expect(metric.textContent).toBe('1350 units')
  })

  it('heads for a value that arrives mid-count and ends on it', async () => {
    const { metric, rerender } = renderMetric(1200)

    rerender(2400)

    expect(screen.getByText('2400 units')).toHaveClass('sr-only')
    await vi.waitFor(() => expect(metric.textContent).toBe('2400 units'), {
      timeout: 3000,
    })
  })

  it('shows the value at once to users who ask for reduced motion', () => {
    motion.reduced = true

    const { metric } = renderMetric(1200)

    expect(metric.textContent).toBe('1200 units')
  })
})
