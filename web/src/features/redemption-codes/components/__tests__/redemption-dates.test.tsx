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
import { flexRender } from '@tanstack/react-table'
import { render, screen } from '@testing-library/react'
import { expect, test } from 'vitest'

import { useDataTable } from '@/components/data-table'

import type { Redemption } from '../../types'
import { useRedemptionsColumns } from '../redemptions-columns'

const CREATED = 1_765_284_344
const PAST = 1_000_000_000
const FUTURE = 4_000_000_000
const QUOTA = 100
const MS_PER_SECOND = 1000
// Content width of the table pane on a 1920 px screen with the sidebar open,
// measured in Chromium. The table's minimum width must fit in it.
const WIDE_DESKTOP_PANE_WIDTH = 1486
// A whole date and time on one line. Matches "2025-12-09 12:45:44"; rejects
// the clipped "2025-12-09 12:45:4".
// https://regex101.com/?regex=%5E%5Cd%7B4%7D-%5Cd%7B2%7D-%5Cd%7B2%7D%20%5Cd%7B2%7D%3A%5Cd%7B2%7D%3A%5Cd%7B2%7D%24&testString=2025-12-09%2012%3A45%3A44
const WHOLE_DATE_TIME = /^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}$/

function code(expiredTime: number): Redemption {
  return {
    id: 1,
    user_id: 1,
    name: 'Welcome credit',
    key: 'key-1',
    status: 1,
    quota: QUOTA,
    created_time: CREATED,
    redeemed_time: 0,
    expired_time: expiredTime,
    used_user_id: 0,
  }
}

function DateCells(props: { code: Redemption }) {
  const columns = useRedemptionsColumns()
  const { table } = useDataTable({ data: [props.code], columns })
  const cells = table.getRowModel().rows[0].getVisibleCells()
  return (
    <>
      {cells
        .filter((cell) =>
          ['created_time', 'expired_time'].includes(cell.column.id)
        )
        .map((cell) => (
          <div key={cell.id} data-testid={cell.column.id}>
            {flexRender(cell.column.columnDef.cell, cell.getContext())}
          </div>
        ))}
    </>
  )
}

function TableFloor() {
  const columns = useRedemptionsColumns()
  const { table } = useDataTable({ data: [code(FUTURE)], columns })
  // DataTableView sets the table's minimum width to the sum of column sizes.
  const floor = table
    .getVisibleLeafColumns()
    .reduce((sum, column) => sum + column.getSize(), 0)
  return <output>{floor}</output>
}

function timeIn(testId: string) {
  const time = screen.getByTestId(testId).querySelector('time')
  expect(time).not.toBeNull()
  return time as HTMLTimeElement
}

test('shows the whole creation date as a time element, as the users table does', () => {
  render(<DateCells code={code(FUTURE)} />)

  const created = timeIn('created_time')
  expect(created.dateTime).toBe(new Date(CREATED * MS_PER_SECOND).toISOString())
  expect(created.textContent).toMatch(WHOLE_DATE_TIME)
})

test('marks a past expiry date and leaves a future one plain', () => {
  const { unmount } = render(<DateCells code={code(PAST)} />)
  expect(timeIn('expired_time')).toHaveClass('text-destructive')
  unmount()

  render(<DateCells code={code(FUTURE)} />)
  expect(timeIn('expired_time')).not.toHaveClass('text-destructive')
})

test('keeps the Never badge for a code without an expiry date', () => {
  render(<DateCells code={code(0)} />)

  const cell = screen.getByTestId('expired_time')
  expect(cell).toHaveTextContent('Never')
  expect(cell.querySelector('time')).toBeNull()
})

test('fits on a wide desktop, so no column slides under the pinned actions', () => {
  render(<TableFloor />)

  const floor = Number(screen.getByRole('status').textContent)
  expect(floor).toBeLessThanOrEqual(WIDE_DESKTOP_PANE_WIDTH)
})
