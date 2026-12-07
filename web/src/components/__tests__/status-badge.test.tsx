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
import { beforeEach, describe, expect, test, vi } from 'vitest'

import { StatusBadge, StatusBadgeTypeContext } from '../status-badge'

const copyToClipboard = vi.fn()

vi.mock('@/hooks/use-copy-to-clipboard', () => ({
  useCopyToClipboard: () => ({ copyToClipboard }),
}))

beforeEach(() => {
  copyToClipboard.mockClear()
})

describe('status badge', () => {
  test('a status tone is a tinted chip with readable text', () => {
    render(<StatusBadge label='Enabled' variant='success' />)

    const badge = screen.getByText('Enabled').closest('[data-slot]')
    expect(badge).toHaveAttribute('data-slot', 'status-badge')
    expect(badge).toHaveClass('bg-success-subtle', 'text-success')
  })

  test('color aliases resolve to the tone they mean', () => {
    render(
      <>
        <StatusBadge label='Failed' variant='red' />
        <StatusBadge label='Queued' variant='yellow' />
        <StatusBadge label='Archived' variant='grey' />
      </>
    )

    expect(screen.getByText('Failed').closest('[data-slot]')).toHaveClass(
      'bg-destructive-subtle',
      'text-destructive'
    )
    expect(screen.getByText('Queued').closest('[data-slot]')).toHaveClass(
      'bg-warning-subtle',
      'text-warning-text'
    )
    expect(screen.getByText('Archived').closest('[data-slot]')).toHaveClass(
      'bg-muted',
      'text-muted-foreground'
    )
  })

  test('a label color is a neutral outlined chip marked by a colored dot', () => {
    render(<StatusBadge label='default' variant='blue' />)

    const badge = screen.getByText('default').closest('[data-slot]')
    expect(badge).toHaveClass('border-border-strong', 'text-foreground')
    expect(badge).not.toHaveClass('bg-info-subtle')
    expect(badge?.querySelector('[aria-hidden=true]')).toHaveClass('bg-chart-2')
  })

  test('a label color in the text type is colored text without a dot', () => {
    render(<StatusBadge label='default' variant='blue' type='text' />)

    const badge = screen.getByText('default').closest('[data-slot]')
    expect(badge).toHaveClass('text-chart-2-text', 'px-0')
    expect(badge?.querySelector('[aria-hidden=true]')).toBeNull()
  })

  test('clicking a badge copies its label', () => {
    render(<StatusBadge label='sk-demo' variant='neutral' />)

    fireEvent.click(screen.getByText('sk-demo'))

    expect(copyToClipboard).toHaveBeenCalledWith('sk-demo')
  })

  test('copyText overrides the label as the copied value', () => {
    render(<StatusBadge label='sk-***' copyText='sk-full-key' />)

    fireEvent.click(screen.getByText('sk-***'))

    expect(copyToClipboard).toHaveBeenCalledWith('sk-full-key')
  })

  test('a badge that is not copyable does nothing on click', () => {
    render(<StatusBadge label='Enabled' variant='success' copyable={false} />)

    const badge = screen.getByText('Enabled').closest('[data-slot]')
    fireEvent.click(screen.getByText('Enabled'))

    expect(copyToClipboard).not.toHaveBeenCalled()
    expect(badge).not.toHaveClass('cursor-copy')
  })

  test('the text type from context drops the chip surface', () => {
    render(
      <StatusBadgeTypeContext.Provider value='text'>
        <StatusBadge label='Enabled' variant='success' />
      </StatusBadgeTypeContext.Provider>
    )

    const badge = screen.getByText('Enabled').closest('[data-slot]')
    expect(badge).toHaveClass('text-success', 'px-0')
    expect(badge).not.toHaveClass('bg-success-subtle')
  })
})
