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
import { cleanup, render } from '@testing-library/react'
import { afterEach, expect, test } from 'vitest'

import { Response } from '../response'

afterEach(() => {
  cleanup()
})

test('a fenced code block shows its lines without a trailing empty one', () => {
  const { container } = render(
    <Response final>
      {['```js', 'const a = 1', 'a + 1', '```'].join('\n')}
    </Response>
  )

  const lines = [...container.querySelectorAll('.cm-line')].map(
    (line) => line.textContent
  )
  expect(lines).toEqual(['const a = 1', 'a + 1'])
})
