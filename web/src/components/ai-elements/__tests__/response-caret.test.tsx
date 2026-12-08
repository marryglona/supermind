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

import { Response } from '../response'

// The caret itself is a pseudo-element in styles/index.css that follows the
// last paragraph, heading or list item of a response marked as streaming.
test('ends an answer in a caret while it streams and drops it when it is final', () => {
  const { container, rerender } = render(
    <Response final={false}>Hello world</Response>
  )
  const response = container.querySelector('[data-slot="response"]')

  expect(response).toHaveAttribute('data-streaming')
  expect(response?.lastElementChild?.tagName).toBe('P')

  rerender(<Response final>Hello world</Response>)

  expect(response).not.toHaveAttribute('data-streaming')
})

test('shows no caret on an answer loaded from history', () => {
  const { container } = render(<Response>Hello world</Response>)

  expect(container.querySelector('[data-slot="response"]')).not.toHaveAttribute(
    'data-streaming'
  )
})
