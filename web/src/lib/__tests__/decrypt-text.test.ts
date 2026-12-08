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

import { scrambleText } from '../decrypt-text'

describe('scrambleText', () => {
  const text = 'One key. Every model.'

  it('shows the final text once the decrypt is complete', () => {
    expect(scrambleText(text, 1)).toBe(text)
  })

  it('hides every character at the start but keeps the spaces and the length', () => {
    const start = scrambleText(text, 0)

    expect([...start]).toHaveLength([...text].length)
    for (const [index, char] of [...text].entries()) {
      if (char === ' ') {
        expect(start[index]).toBe(' ')
      } else {
        expect(start[index]).not.toBe(char)
      }
    }
  })

  it('locks characters in from the start as the decrypt runs', () => {
    const halfway = scrambleText(text, 0.5)
    const lockedCount = Math.floor(text.length / 2)

    expect(halfway.slice(0, lockedCount)).toBe(text.slice(0, lockedCount))
    expect(halfway.slice(lockedCount)).not.toBe(text.slice(lockedCount))
  })

  it('decrypts Cyrillic text character by character', () => {
    const russian = 'Один ключ. Все модели.'

    expect(scrambleText(russian, 1)).toBe(russian)
    expect([...scrambleText(russian, 0.3)]).toHaveLength(russian.length)
  })
})
