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
import { describe, expect, it } from 'vitest'

import { getLogRowIds } from '../row-ids'

const usageLog = (id: number, createdAt: number, requestId: string) => ({
  id,
  created_at: createdAt,
  type: 2,
  request_id: requestId,
})

describe('getLogRowIds', () => {
  it('keeps the ids of listed usage logs when newer logs arrive on top', () => {
    // The server numbers usage logs by position for users, so `id` moves.
    const before = [usageLog(1, 200, 'req-b'), usageLog(2, 100, 'req-a')]
    const after = [
      usageLog(1, 300, 'req-c'),
      usageLog(2, 200, 'req-b'),
      usageLog(3, 100, 'req-a'),
    ]

    const beforeIds = getLogRowIds('common', before)
    const afterIds = getLogRowIds('common', after)

    expect(afterIds.slice(1)).toEqual(beforeIds)
    expect(beforeIds).not.toContain(afterIds[0])
  })

  it('tells repeated usage logs apart without renaming the older ones', () => {
    const before = [usageLog(1, 100, ''), usageLog(2, 100, '')]
    const after = [usageLog(1, 100, ''), ...before]

    const beforeIds = getLogRowIds('common', before)
    const afterIds = getLogRowIds('common', after)

    expect(new Set(afterIds).size).toBe(3)
    expect(afterIds.slice(1)).toEqual(beforeIds)
  })

  it('names task and drawing logs by their database id', () => {
    const tasks = [{ id: 42 }, { id: 41 }]

    expect(getLogRowIds('task', tasks)).toEqual(['42', '41'])
    expect(getLogRowIds('drawing', tasks)).toEqual(['42', '41'])
  })
})
