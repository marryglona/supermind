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

import { describe, expect, it } from 'vitest'

import { THEME_COLOR } from '@/lib/theme-storage'

// The browser chrome color is written in three places that cannot import each
// other: the stylesheet, the pre-paint markup in index.html, and the provider.
const html = readFileSync(
  resolve(import.meta.dirname, '../../../index.html'),
  'utf8'
)
const themeCss = readFileSync(
  resolve(import.meta.dirname, '../../styles/theme.css'),
  'utf8'
)

function canvasColor(selector: string): string | undefined {
  const start = themeCss.indexOf(`${selector} {`)
  const block = themeCss.slice(start, themeCss.indexOf('\n}', start))
  return /^\s*--background:\s*([^;]+);/m.exec(block)?.[1].trim()
}

describe('browser chrome theme color', () => {
  it('matches the dark canvas in the stylesheet and the initial meta tag', () => {
    expect(canvasColor('.dark')).toBe(THEME_COLOR.dark)
    expect(html).toContain(
      `<meta name="theme-color" content="${THEME_COLOR.dark}" />`
    )
  })

  it('matches the light canvas in the stylesheet and the boot script', () => {
    expect(canvasColor(':root')).toBe(THEME_COLOR.light)
    expect(html).toContain(`setAttribute('content', '${THEME_COLOR.light}')`)
  })
})
