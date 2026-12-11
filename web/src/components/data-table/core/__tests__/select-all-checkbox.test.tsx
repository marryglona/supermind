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
  useReactTable,
  type ColumnDef,
} from '@tanstack/react-table'
import { render, screen } from '@testing-library/react'
import { expect, test } from 'vitest'

import { DataTableSelectAllCheckbox } from '../select-all-checkbox'

type Row = { id: number }

const columns: ColumnDef<Row>[] = [{ accessorKey: 'id' }]

function Fixture(props: { rows: Row[] }) {
  const table = useReactTable({
    data: props.rows,
    columns,
    getCoreRowModel: getCoreRowModel(),
  })
  return <DataTableSelectAllCheckbox table={table} />
}

test('select all is disabled while the page has no rows', () => {
  const { rerender } = render(<Fixture rows={[]} />)
  expect(screen.getByRole('checkbox', { name: 'Select all' })).toHaveAttribute(
    'aria-disabled',
    'true'
  )

  rerender(<Fixture rows={[{ id: 1 }]} />)
  expect(
    screen.getByRole('checkbox', { name: 'Select all' })
  ).not.toHaveAttribute('aria-disabled', 'true')
})
