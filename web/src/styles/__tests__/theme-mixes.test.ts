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
import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'

import { expect, test } from 'vitest'

const themeCss = readFileSync(
  resolve(import.meta.dirname, '../theme.css'),
  'utf8'
)

// Mixing two near-neutral colours in a polar space loses their hue: the
// browser renders the result with hue 0, a warm cast on a cool surface.
test('mixes of two opaque theme colours interpolate in oklab', () => {
  const mixes = [...themeCss.matchAll(/color-mix\(([^;]+)\);/g)].map((match) =>
    match[1].replaceAll(/\s+/g, ' ').trim()
  )
  const opaqueMixes = mixes.filter((mix) => !mix.includes('transparent'))

  expect(opaqueMixes.length).toBeGreaterThan(0)
  for (const mix of opaqueMixes) {
    expect(mix).toMatch(/^in oklab,/)
  }
})
