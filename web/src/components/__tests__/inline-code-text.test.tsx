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
import { render } from '@testing-library/react'
import { expect, test } from 'vitest'

import { InlineCodeText } from '../inline-code-text'

test('backtick-quoted parts render as inline code without the backticks', () => {
  const { container } = render(
    <p>
      <InlineCodeText>
        Supports `-thinking` and `-high` suffixes.
      </InlineCodeText>
    </p>
  )

  expect(container).toHaveTextContent('Supports -thinking and -high suffixes.')
  expect(
    [...container.querySelectorAll('code')].map((code) => code.textContent)
  ).toEqual(['-thinking', '-high'])
})

test('copy with an unpaired backtick is shown as written', () => {
  const { container } = render(
    <p>
      <InlineCodeText>Use `default as the value</InlineCodeText>
    </p>
  )

  expect(container).toHaveTextContent('Use `default as the value')
  expect(container.querySelector('code')).toBeNull()
})
