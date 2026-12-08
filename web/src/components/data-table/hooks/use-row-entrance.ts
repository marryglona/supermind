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
import { useState, type CSSProperties } from 'react'

// More new rows than this appear in place: a long stagger delays the data.
const MAX_ENTERING_ROWS = 8

export type RowEntranceProps = {
  'data-row-enter': ''
  style: CSSProperties
}

type RowEntranceState = {
  rowIds: readonly string[]
  entering: ReadonlyMap<string, number>
}

/**
 * Lets rows that a table has not shown before rise into place: the first
 * rows of a load, and the rows a refresh or another page brings in (see
 * `row-enter` in styles/index.css). Pass the row ids in display order. They
 * must name the record rather than its position, or a refresh that adds
 * records would look like the same rows again.
 *
 * Returns the props for a row: the entrance and its place in the stagger for
 * a new row, nothing for one the table already showed.
 */
export function useRowEntrance(
  rowIds: readonly string[]
): (rowId: string) => RowEntranceProps | undefined {
  const [state, setState] = useState<RowEntranceState>(() => ({
    rowIds,
    entering: pickEnteringRows(rowIds, []),
  }))

  let current = state
  const rowsChanged =
    state.rowIds.length !== rowIds.length ||
    state.rowIds.some((rowId, index) => rowId !== rowIds[index])
  if (rowsChanged) {
    current = { rowIds, entering: pickEnteringRows(rowIds, state.rowIds) }
    setState(current)
  }

  return (rowId) => {
    const order = current.entering.get(rowId)
    if (order === undefined) return undefined
    return {
      'data-row-enter': '',
      style: { '--row-enter-order': order } as CSSProperties,
    }
  }
}

function pickEnteringRows(
  rowIds: readonly string[],
  shownIds: readonly string[]
): Map<string, number> {
  const shown = new Set(shownIds)
  const entering = new Map<string, number>()
  for (const rowId of rowIds) {
    if (entering.size === MAX_ENTERING_ROWS) break
    if (!shown.has(rowId)) entering.set(rowId, entering.size)
  }
  return entering
}
