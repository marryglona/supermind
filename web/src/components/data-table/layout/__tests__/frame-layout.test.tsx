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
import { describe, expect, test } from 'vitest'

import { getResolvedColumnClassName } from '../../core/column-pinning'
import { DataTablePage } from '../data-table-page'

const rows = [{ id: 1, name: 'Production gateway' }]

const columns: ColumnDef<(typeof rows)[number]>[] = [
  { accessorKey: 'name', header: 'Name' },
]

function Fixture(props: { toolbar?: React.ReactNode }) {
  const table = useReactTable({
    data: rows,
    columns,
    getCoreRowModel: getCoreRowModel(),
  })
  return (
    <DataTablePage
      table={table}
      columns={columns}
      showPagination={false}
      toolbar={props.toolbar}
      toolbarProps={{ searchPlaceholder: 'Filter by name...' }}
    />
  )
}

describe('data table frame', () => {
  test('the filter bar and the table read as one frame', () => {
    render(<Fixture />)

    const toolbar = screen.getByRole('group', { name: 'Filters' })
    const frame = screen
      .getByRole('table')
      .closest('[data-slot=data-table-frame]')

    expect(toolbar).toHaveAttribute('data-slot', 'data-table-toolbar')
    expect(frame).not.toBeNull()
    expect(toolbar.parentElement).toBe(frame?.parentElement)
    expect(toolbar.parentElement).toHaveAttribute('data-joined', 'true')
  })

  test('a custom toolbar keeps its own frame', () => {
    render(<Fixture toolbar={<div>Custom filters</div>} />)

    const frame = screen
      .getByRole('table')
      .closest('[data-slot=data-table-frame]')

    expect(frame?.parentElement).not.toHaveAttribute('data-joined')
  })

  test('a pinned cell matches the row it sits in and is edged by a hairline', () => {
    const className = getResolvedColumnClassName(undefined, [
      { columnId: 'actions', side: 'right' },
    ])('actions', 'cell')

    expect(className).toContain('bg-table-row')
    expect(className).toContain('group-hover:bg-table-row-hover')
    expect(className).toContain('border-s')
    expect(className).not.toContain('hsl(')
    expect(className).not.toContain('bg-background')
  })

  test('a column pinned on the left is edged on its trailing side', () => {
    const className = getResolvedColumnClassName(undefined, [
      { columnId: 'select', side: 'left' },
    ])('select', 'header')

    expect(className).toContain('border-e')
    expect(className).not.toContain('hsl(')
  })
})
