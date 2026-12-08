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
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { DecryptText } from '../decrypt-text'

const motion = vi.hoisted(() => ({ reduced: false }))

vi.mock('motion/react', async (importOriginal) => ({
  ...(await importOriginal<typeof import('motion/react')>()),
  useReducedMotion: () => motion.reduced,
}))

const TEXT = 'One key. Every model.'
const KEY = 'test:headline-decrypted'

function renderHeadline() {
  return render(
    <p data-testid='headline'>
      <DecryptText text={TEXT} sessionKey={KEY} />
    </p>
  )
}

beforeEach(() => {
  motion.reduced = false
  sessionStorage.clear()
})

afterEach(() => {
  sessionStorage.clear()
})

describe('DecryptText', () => {
  it('decrypts into the final text while assistive technology reads the final text', async () => {
    renderHeadline()
    const headline = screen.getByTestId('headline')
    const scrambled = headline.querySelector('[aria-hidden="true"]')

    expect(scrambled?.textContent).toHaveLength(TEXT.length)
    expect(scrambled?.textContent).not.toBe(TEXT)
    expect(screen.getByText(TEXT)).toHaveClass('sr-only')

    await vi.waitFor(() => expect(headline.textContent).toBe(TEXT), {
      timeout: 3000,
    })
    expect(headline.querySelector('[aria-hidden]')).toBeNull()
  })

  it('plays once a session: the next visit shows the final text at once', async () => {
    const first = renderHeadline()
    await vi.waitFor(
      () => expect(screen.getByTestId('headline').textContent).toBe(TEXT),
      { timeout: 3000 }
    )
    first.unmount()

    renderHeadline()

    expect(screen.getByTestId('headline').textContent).toBe(TEXT)
  })

  it('shows the final text at once to users who ask for reduced motion', () => {
    motion.reduced = true

    renderHeadline()

    expect(screen.getByTestId('headline').textContent).toBe(TEXT)
  })

  it('does not replay on every visit when session storage is unavailable', () => {
    vi.spyOn(Storage.prototype, 'getItem').mockImplementation(() => {
      throw new DOMException('Blocked', 'SecurityError')
    })

    renderHeadline()

    expect(screen.getByTestId('headline').textContent).toBe(TEXT)
  })
})
