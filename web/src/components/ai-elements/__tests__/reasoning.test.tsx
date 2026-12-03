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
import { act, cleanup, render, screen } from '@testing-library/react'
import { afterEach, describe, expect, test, vi } from 'vitest'

import { Reasoning, ReasoningContent, ReasoningTrigger } from '../reasoning'

afterEach(() => {
  cleanup()
  vi.useRealTimers()
})

function renderReasoning(isStreaming: boolean) {
  return (
    <Reasoning defaultOpen isStreaming={isStreaming}>
      <ReasoningTrigger />
      <ReasoningContent>thoughts</ReasoningContent>
    </Reasoning>
  )
}

describe('Reasoning', () => {
  test('finished reasoning starts collapsed', () => {
    render(renderReasoning(false))

    expect(screen.getByRole('button').getAttribute('aria-expanded')).toBe(
      'false'
    )
  })

  test('streaming reasoning stays open, then collapses after it ends', () => {
    vi.useFakeTimers()
    const { rerender } = render(renderReasoning(true))
    expect(screen.getByRole('button').getAttribute('aria-expanded')).toBe(
      'true'
    )

    rerender(renderReasoning(false))
    act(() => {
      vi.advanceTimersByTime(1000)
    })

    expect(screen.getByRole('button').getAttribute('aria-expanded')).toBe(
      'false'
    )
  })
})
