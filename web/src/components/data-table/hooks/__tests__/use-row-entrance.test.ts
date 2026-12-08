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
import { renderHook } from '@testing-library/react'
import { describe, expect, it } from 'vitest'

import { useRowEntrance } from '../use-row-entrance'

const ids = (prefix: string, count: number) =>
  Array.from({ length: count }, (_, index) => `${prefix}${index + 1}`)

function enteringOrders(
  getEntrance: ReturnType<typeof useRowEntrance>,
  rowIds: string[]
) {
  return Object.fromEntries(
    rowIds.flatMap((rowId) => {
      const props = getEntrance(rowId)
      if (!props) return []
      const style = props.style as Record<string, unknown>
      return [[rowId, style['--row-enter-order']]]
    })
  )
}

describe('useRowEntrance', () => {
  it('staggers the first eight rows of a load and shows the rest in place', () => {
    const rows = ids('log', 12)

    const { result } = renderHook(() => useRowEntrance(rows))

    expect(enteringOrders(result.current, rows)).toEqual({
      log1: 0,
      log2: 1,
      log3: 2,
      log4: 3,
      log5: 4,
      log6: 5,
      log7: 6,
      log8: 7,
    })
    expect(result.current('log1')).toMatchObject({ 'data-row-enter': '' })
  })

  it('lets only the rows a refresh brings in enter, in display order', () => {
    const before = ids('log', 5)
    const after = ['new1', 'new2', ...before]
    const { result, rerender } = renderHook(
      (props: { rows: string[] }) => useRowEntrance(props.rows),
      { initialProps: { rows: before } }
    )

    rerender({ rows: after })

    expect(enteringOrders(result.current, after)).toEqual({ new1: 0, new2: 1 })
  })

  it('keeps the entrance unchanged when the table renders the same rows again', () => {
    const rows = ids('log', 3)
    const { result, rerender } = renderHook(
      (props: { rows: string[] }) => useRowEntrance(props.rows),
      { initialProps: { rows } }
    )

    rerender({ rows: [...rows] })

    expect(enteringOrders(result.current, rows)).toEqual({
      log1: 0,
      log2: 1,
      log3: 2,
    })
  })

  it('lets every row of another page enter, up to eight', () => {
    const { result, rerender } = renderHook(
      (props: { rows: string[] }) => useRowEntrance(props.rows),
      { initialProps: { rows: ids('page1-', 3) } }
    )
    const nextPage = ids('page2-', 3)

    rerender({ rows: nextPage })

    expect(enteringOrders(result.current, nextPage)).toEqual({
      'page2-1': 0,
      'page2-2': 1,
      'page2-3': 2,
    })
  })

  it('lets nothing enter when a refresh brings no new rows', () => {
    const rows = ids('log', 3)
    const { result, rerender } = renderHook(
      (props: { rows: string[] }) => useRowEntrance(props.rows),
      { initialProps: { rows } }
    )

    rerender({ rows: rows.slice(1) })

    expect(enteringOrders(result.current, rows)).toEqual({})
  })
})
