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
import { expect, it } from 'vitest'

import { RankingsHero } from '../components/rankings-hero'
import type { RankingPeriod } from '../types'

function PeriodSelector() {
  const [period, setPeriod] = useState<RankingPeriod>('week')
  return <RankingsHero period={period} onPeriodChange={setPeriod} />
}

it('lets a keyboard user change the period and exposes the selected interval', async () => {
  const user = userEvent.setup()
  render(<PeriodSelector />)
  const week = screen.getByRole('button', { name: '7 days', pressed: true })
  week.focus()
  await user.keyboard('{ArrowRight}{Enter}')
  expect(
    screen.getByRole('button', { name: '30 days', pressed: true })
  ).toHaveFocus()
  expect(week).toHaveAttribute('aria-pressed', 'false')
})
