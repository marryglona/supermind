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
import { fireEvent, render, screen } from '@testing-library/react'
import { describe, expect, test } from 'vitest'

import { Response } from '../response'

const PNG_DATA_URL =
  'data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNkYPhfDwAChwGA60e6kgAAAABJRU5ErkJggg=='

describe('Response markdown images', () => {
  test('does not request a remote image until the reader loads it', () => {
    render(<Response>![chart](https://tracker.example/pixel.png)</Response>)

    expect(screen.queryByRole('img')).toBeNull()
    expect(screen.getByText(/tracker\.example/)).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: 'Load image' }))

    const image = screen.getByRole('img', { name: 'chart' })
    expect(image).toHaveAttribute('src', 'https://tracker.example/pixel.png')
    expect(image).toHaveAttribute('referrerpolicy', 'no-referrer')
  })

  test('shows an inline data image immediately', () => {
    render(<Response>{`![dot](${PNG_DATA_URL})`}</Response>)

    expect(screen.getByRole('img', { name: 'dot' })).toHaveAttribute(
      'src',
      PNG_DATA_URL
    )
    expect(screen.queryByRole('button', { name: 'Load image' })).toBeNull()
  })

  test.each([
    ['a script URL', 'javascript:alert(1)'],
    ['a non-image data URL', 'data:text/html;base64,PGgxPg=='],
    ['a URL relative to the console', '/api/user/logout'],
  ])('neither loads nor offers to load %s', (_label, src) => {
    render(<Response>{`![blocked](${src})`}</Response>)

    expect(screen.queryByRole('img')).toBeNull()
    expect(screen.queryByRole('button', { name: 'Load image' })).toBeNull()
    expect(screen.getByText('blocked')).toBeInTheDocument()
  })
})
