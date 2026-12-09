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
import { afterEach, beforeEach, expect, it, vi } from 'vitest'

import { CompactDateTimeRangePicker } from '../compact-date-time-range-picker'

beforeEach(() => {
  vi.useFakeTimers({ toFake: ['Date'] })
  vi.setSystemTime(new Date(2026, 11, 9, 15, 30))
})

afterEach(() => vi.useRealTimers())

it.each([
  ['7 days', new Date(2026, 11, 3)],
  ['30 days', new Date(2026, 10, 10)],
])(
  'the %s preset covers today and the days before it, from midnight',
  async (name, start) => {
    const user = userEvent.setup()
    const onChange = vi.fn()
    render(<CompactDateTimeRangePicker onChange={onChange} />)

    await user.click(screen.getByRole('button', { name: 'Date Range' }))
    await user.click(screen.getByRole('button', { name }))

    expect(onChange).toHaveBeenCalledWith({
      start,
      end: new Date(2026, 11, 9, 23, 59, 59, 999),
    })
  }
)
