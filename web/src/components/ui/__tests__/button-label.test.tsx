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
import { render, screen } from '@testing-library/react'
import { Loader2Icon, PlusIcon } from 'lucide-react'
import { describe, expect, test } from 'vitest'

import { Button } from '../button'
import { Calendar } from '../calendar'

// The label sits in one span trimmed to its capitals, so the capitals, not the
// font's rounded line box, are centred in the button.
describe('button label', () => {
  test('wraps a run of text children in one trimmed label', () => {
    const count = 3
    render(
      <Button>
        <PlusIcon data-testid='icon' />
        Delete ({count})
      </Button>
    )

    const button = screen.getByRole('button', { name: 'Delete (3)' })
    const labels = button.querySelectorAll('[data-slot=button-label]')
    expect(labels).toHaveLength(1)
    expect(labels[0]).toHaveTextContent('Delete (3)')
    expect(labels[0].className).toContain('text-box:trim-both')
    expect(button.firstElementChild).toBe(screen.getByTestId('icon'))
  })

  test('keeps caller elements and the whitespace between them as they are', () => {
    render(
      <Button>
        <PlusIcon data-testid='icon' /> <span data-testid='own'>Add</span>
      </Button>
    )

    const button = screen.getByRole('button', { name: 'Add' })
    expect(button.querySelector('[data-slot=button-label]')).toBeNull()
    expect(screen.getByTestId('own').parentElement).toBe(button)
  })

  test('leaves icon-only buttons unchanged', () => {
    render(
      <Button aria-label='Add'>
        <PlusIcon />
      </Button>
    )

    const button = screen.getByRole('button', { name: 'Add' })
    expect(button.querySelector('[data-slot=button-label]')).toBeNull()
    expect(button.children).toHaveLength(1)
  })

  test('wraps text on either side of an icon separately', () => {
    render(
      <Button>
        Next
        <PlusIcon />
        page
      </Button>
    )

    const labels = screen
      .getByRole('button')
      .querySelectorAll('[data-slot=button-label]')
    expect([...labels].map((label) => label.textContent)).toEqual([
      'Next',
      'page',
    ])
  })

  test('keeps the label mounted when an icon comes and goes', () => {
    const { rerender } = render(<Button>Save</Button>)
    const label = screen.getByText('Save')

    rerender(
      <Button>
        <Loader2Icon />
        Save
      </Button>
    )
    expect(screen.getByText('Save')).toBe(label)

    rerender(<Button>Save</Button>)
    expect(screen.getByText('Save')).toBe(label)
  })

  test('leaves calendar day numbers at the button text size', () => {
    render(<Calendar mode='single' defaultMonth={new Date(2026, 11, 1)} />)

    const day = screen.getByText('15')
    expect(day).toHaveAttribute('data-slot', 'button-label')
    expect(day.closest('button')?.className).not.toContain('[&>span]')
  })
})
