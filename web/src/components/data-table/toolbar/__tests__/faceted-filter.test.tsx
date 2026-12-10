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
  getCoreRowModel,
  getFilteredRowModel,
  useReactTable,
  type ColumnFiltersState,
} from '@tanstack/react-table'
import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { useState } from 'react'
import { expect, it } from 'vitest'

import { DataTableToolbar } from '../toolbar'

const rows = [
  { name: 'alpha', status: 'enabled' },
  { name: 'beta', status: 'disabled' },
  { name: 'gamma', status: 'expired' },
]

// A module constant, like the status options of the API keys page: the
// filter's props stay the same object while its column's filter changes.
const options = [
  { value: 'enabled', label: 'Enabled' },
  { value: 'disabled', label: 'Disabled' },
  { value: 'expired', label: 'Expired' },
]

function Fixture(props: { singleSelect?: boolean }) {
  const [columnFilters, setColumnFilters] = useState<ColumnFiltersState>([])
  const table = useReactTable({
    data: rows,
    columns: [
      { accessorKey: 'name' },
      {
        accessorKey: 'status',
        filterFn: (row, id, value: string[]) =>
          value.includes(row.getValue<string>(id)),
      },
    ],
    getCoreRowModel: getCoreRowModel(),
    getFilteredRowModel: getFilteredRowModel(),
    state: { columnFilters },
    onColumnFiltersChange: setColumnFilters,
  })
  // A stable filter list, so the toolbar renders again only because the
  // table's state changed.
  const [filters] = useState(() => [
    {
      columnId: 'status',
      title: 'Status',
      options,
      singleSelect: props.singleSelect,
    },
  ])
  return (
    <>
      <DataTableToolbar table={table} filters={filters} />
      <ul aria-label='Rows'>
        {table.getRowModel().rows.map((row) => (
          <li key={row.id}>{row.original.name}</li>
        ))}
      </ul>
    </>
  )
}

function visibleRows() {
  return within(screen.getByRole('list', { name: 'Rows' }))
    .queryAllByRole('listitem')
    .map((item) => item.textContent)
}

function checkedOptions() {
  return screen
    .getAllByRole('option')
    .filter((option) => option.getAttribute('aria-checked') === 'true')
    .map((option) => option.textContent)
}

it('shows each click on an option at once, in the list and on the button', async () => {
  const user = userEvent.setup()
  render(<Fixture />)

  await user.click(screen.getByRole('button', { name: 'Status' }))
  await user.click(screen.getByRole('option', { name: 'Enabled' }))

  expect(checkedOptions()).toEqual(['Enabled'])
  // The trigger's name starts with its title and then lists the choice:
  // matches 'Status Enabled', rejects 'Model'.
  expect(screen.getByRole('button', { name: /^Status/ })).toHaveTextContent(
    'Enabled'
  )
  expect(visibleRows()).toEqual(['alpha'])

  await user.click(screen.getByRole('option', { name: 'Disabled' }))

  expect(checkedOptions()).toEqual(['Enabled', 'Disabled'])
  expect(visibleRows()).toEqual(['alpha', 'beta'])

  await user.click(screen.getByRole('option', { name: 'Enabled' }))

  expect(checkedOptions()).toEqual(['Disabled'])
  expect(visibleRows()).toEqual(['beta'])
})

it('moves a single-select filter from one option to the next and clears it on a second click', async () => {
  const user = userEvent.setup()
  render(<Fixture singleSelect />)

  await user.click(screen.getByRole('button', { name: 'Status' }))
  await user.click(screen.getByRole('option', { name: 'Enabled' }))

  expect(checkedOptions()).toEqual(['Enabled'])
  expect(visibleRows()).toEqual(['alpha'])

  await user.click(screen.getByRole('option', { name: 'Expired' }))

  expect(checkedOptions()).toEqual(['Expired'])
  expect(visibleRows()).toEqual(['gamma'])

  await user.click(screen.getByRole('option', { name: 'Expired' }))

  expect(checkedOptions()).toEqual([])
  expect(visibleRows()).toEqual(['alpha', 'beta', 'gamma'])
  expect(screen.getByRole('button', { name: 'Status' })).toBeVisible()
})
