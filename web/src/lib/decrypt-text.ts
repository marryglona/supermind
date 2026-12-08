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
// Glyphs shown in place of characters that have not locked in yet.
const GLYPHS = '01<>/\\[]{}#$%&*+=?!~'
// How many times the unlocked glyphs change over a whole run.
const GLYPH_FRAMES = 18

/**
 * The text `progress` (0 to 1) of the way through a decrypt: characters
 * lock in from the start while the rest cycle through code glyphs. Spaces
 * never change, so the text breaks into the same lines throughout; in a
 * monospace font no glyph changes the width either.
 */
export function scrambleText(text: string, progress: number): string {
  const clamped = Math.min(Math.max(progress, 0), 1)
  const chars = [...text]
  const lockedCount = Math.floor(clamped * chars.length)
  const frame = Math.floor(clamped * GLYPH_FRAMES)

  return chars
    .map((char, index) => {
      if (index < lockedCount || /\s/.test(char)) return char
      const seed = index * 7 + frame * 13 + (char.codePointAt(0) ?? 0)
      return GLYPHS[seed % GLYPHS.length]
    })
    .join('')
}
