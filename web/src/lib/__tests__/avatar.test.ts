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

import { getAvatarColor, getUserAvatarStyle } from '../avatar'

function parseRgb(css: string): number[] {
  const match = /^rgb\((\d{1,3}) (\d{1,3}) (\d{1,3})\)$/.exec(css)
  if (!match) throw new Error(`Expected an rgb() color, got ${css}`)
  return match.slice(1).map(Number)
}

function contrastWithWhite(channels: number[]): number {
  const [red, green, blue] = channels.map((channel) => {
    const value = channel / 255
    return value <= 0.04045 ? value / 12.92 : ((value + 0.055) / 1.055) ** 2.4
  })
  const luminance = 0.2126 * red + 0.7152 * green + 0.0722 * blue
  return 1.05 / (luminance + 0.05)
}

describe('avatar colors', () => {
  it('keeps the white initial at 4.5:1 or more on every hue', () => {
    for (let hue = 0; hue < 360; hue++) {
      const color = getAvatarColor(hue)

      expect(contrastWithWhite(parseRgb(color)), color).toBeGreaterThanOrEqual(
        4.5
      )
    }
  })

  // Chromium 158 painting oklch(0.5 0.13 hue) on a canvas, for hues inside and
  // outside the sRGB gamut. Chromium converts through XYZ with its own
  // constants, so a channel may differ by one 8-bit step.
  it.each([
    [0, [156, 62, 96]],
    [60, [151, 77, 0]],
    [120, [90, 109, 0]],
    [193, [0, 121, 120]],
    [250, [22, 102, 170]],
    [300, [111, 79, 161]],
  ])('paints hue %i as the browser paints the OKLCH color', (hue, painted) => {
    const channels = parseRgb(getAvatarColor(hue))

    channels.forEach((channel, index) => {
      expect(Math.abs(channel - painted[index])).toBeLessThanOrEqual(1)
    })
  })

  it('draws a white initial on the color of the login', () => {
    const style = getUserAvatarStyle('alice')

    expect(style.color).toBe('white')
    expect(parseRgb(String(style.backgroundColor))).toHaveLength(3)
  })
})
