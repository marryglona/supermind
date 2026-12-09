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
import type { CSSProperties } from 'react'

export type UserAvatarStyle = Pick<CSSProperties, 'backgroundColor' | 'color'>

function hashString(value: string): number {
  let hash = 0
  for (let i = 0; i < value.length; i++) {
    hash = (hash * 31 + value.charCodeAt(i)) >>> 0
  }
  return hash
}

// One OKLCH lightness for every hue keeps the white initial above 4.5:1
// (WCAG 1.4.3); only the hue varies between logins.
const AVATAR_LIGHTNESS = 0.5
const AVATAR_CHROMA = 0.13

// Written as rgb() because the build targets browsers that cannot read
// oklch() (Chrome before 111, Firefox before 113), and an inline style gets no
// fallback from the CSS build. A hue outside sRGB at this chroma is clipped
// per channel, as Chromium paints it.
function oklchToRgb(lightness: number, chroma: number, hue: number): string {
  const radians = (hue * Math.PI) / 180
  const a = chroma * Math.cos(radians)
  const b = chroma * Math.sin(radians)
  // Björn Ottosson's OKLab to linear sRGB matrices.
  const l = (lightness + 0.3963377774 * a + 0.2158037573 * b) ** 3
  const m = (lightness - 0.1055613458 * a - 0.0638541728 * b) ** 3
  const s = (lightness - 0.0894841775 * a - 1.291485548 * b) ** 3
  const channels = [
    4.0767416621 * l - 3.3077115913 * m + 0.2309699292 * s,
    -1.2684380046 * l + 2.6097574011 * m - 0.3413193965 * s,
    -0.0041960863 * l - 0.7034186147 * m + 1.707614701 * s,
  ].map((linear) => {
    const clipped = Math.min(1, Math.max(0, linear))
    const encoded =
      clipped <= 0.0031308
        ? clipped * 12.92
        : 1.055 * clipped ** (1 / 2.4) - 0.055
    return Math.round(encoded * 255)
  })
  return `rgb(${channels.join(' ')})`
}

/** The avatar fill for a hue in degrees, as an rgb() color. */
export function getAvatarColor(hue: number): string {
  return oklchToRgb(AVATAR_LIGHTNESS, AVATAR_CHROMA, hue)
}

export function getUserAvatarStyle(name: string): UserAvatarStyle {
  return {
    backgroundColor: getAvatarColor(hashString(name) % 360),
    color: 'white',
  }
}

export function getUserAvatarFallback(name: string): string {
  return name.trim().charAt(0).toUpperCase() || '?'
}
