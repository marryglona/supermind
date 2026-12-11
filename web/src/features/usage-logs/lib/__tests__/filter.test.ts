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

import { buildSearchParams } from '../filter'

describe('buildSearchParams', () => {
  it('drops the spaces a pasted id carries, since the server matches ids exactly', () => {
    expect(
      buildSearchParams(
        {
          requestId: ' req-1\n',
          upstreamRequestId: '  ',
          model: ' gpt-4o ',
          channel: ' 3 ',
        },
        'common'
      )
    ).toEqual({ requestId: 'req-1', model: 'gpt-4o', channel: '3' })
    expect(buildSearchParams({ taskId: ' task_1 ' }, 'task')).toEqual({
      filter: 'task_1',
    })
    expect(buildSearchParams({ mjId: '   ' }, 'drawing')).toEqual({})
  })
})
