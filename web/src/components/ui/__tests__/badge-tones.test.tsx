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
import { describe, expect, test } from 'vitest'

import { Badge } from '../badge'

describe('badge tones', () => {
  test('a badge without a tone is neutral, so color stays a signal', () => {
    render(<Badge>Draft</Badge>)

    expect(screen.getByText('Draft')).toHaveClass(
      'bg-muted',
      'text-muted-foreground'
    )
  })

  test.each([
    ['brand', 'bg-brand-subtle', 'text-signal'],
    ['success', 'bg-success-subtle', 'text-success'],
    ['warning', 'bg-warning-subtle', 'text-warning-text'],
    ['danger', 'bg-destructive-subtle', 'text-destructive'],
    ['info', 'bg-info-subtle', 'text-info'],
  ] as const)(
    'the %s tone pairs its tinted surface with readable text',
    (tone, surface, text) => {
      render(<Badge tone={tone}>Status</Badge>)

      expect(screen.getByText('Status')).toHaveClass(surface, text)
    }
  )

  test('the outline appearance draws the tone as a border without a fill', () => {
    render(
      <Badge tone='success' appearance='outline'>
        Active
      </Badge>
    )

    const badge = screen.getByText('Active')
    expect(badge).toHaveClass('border-success-border', 'text-success')
    expect(badge).not.toHaveClass('bg-success-subtle')
  })

  test('the plain appearance keeps only the tone color', () => {
    render(
      <Badge tone='danger' appearance='plain'>
        Failed
      </Badge>
    )

    const badge = screen.getByText('Failed')
    expect(badge).toHaveClass('text-destructive', 'px-0')
    expect(badge).not.toHaveClass('bg-destructive-subtle')
  })

  test('renders as a link when asked, keeping the tone', () => {
    render(
      <Badge tone='info' render={<a href='/docs' />}>
        Docs
      </Badge>
    )

    expect(screen.getByRole('link', { name: 'Docs' })).toHaveClass(
      'bg-info-subtle'
    )
  })
})
