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

import { describe, expect, test } from 'vitest'

import { textColorMap } from '../status-badge'

// Badge text is small (text-sm), so WCAG 2.1 AA asks for 4.5:1 against what it sits on.
const MINIMUM_CONTRAST = 4.5

const themeCss = readFileSync(
  resolve(import.meta.dirname, '../../styles/theme.css'),
  'utf8'
)

function themeVariables(selector: string): Map<string, string> {
  const start = themeCss.indexOf(`${selector} {`)
  const block = themeCss.slice(start, themeCss.indexOf('\n}', start))
  return new Map(
    [...block.matchAll(/^\s*(--[\w-]+):\s*([^;]+);/gm)].map((match) => [
      match[1],
      match[2].trim(),
    ])
  )
}

function resolveVariable(name: string, scopes: Map<string, string>[]): string {
  const value = scopes
    .map((scope) => scope.get(name))
    .find((found) => found !== undefined)
  if (value === undefined) throw new Error(`${name} is not defined`)
  const reference = /^var\((--[\w-]+)\)$/.exec(value)
  return reference ? resolveVariable(reference[1], scopes) : value
}

// Linear sRGB channels of a #rrggbb or oklch(L C h) color.
function linearRgb(color: string): number[] {
  const hex = /^#([\da-f]{6})$/i.exec(color)
  if (hex) {
    return [0, 2, 4].map((offset) => {
      const channel =
        Number.parseInt(hex[1].slice(offset, offset + 2), 16) / 255
      return channel <= 0.04045
        ? channel / 12.92
        : ((channel + 0.055) / 1.055) ** 2.4
    })
  }
  const oklch = /^oklch\(([\d.]+) ([\d.]+) ([\d.]+)\)$/.exec(color)
  if (!oklch) throw new Error(`unsupported color ${color}`)
  const [lightness, chroma, hue] = oklch.slice(1).map(Number)
  const a = chroma * Math.cos((hue * Math.PI) / 180)
  const b = chroma * Math.sin((hue * Math.PI) / 180)
  const l = (lightness + 0.3963377774 * a + 0.2158037573 * b) ** 3
  const m = (lightness - 0.1055613458 * a - 0.0638541728 * b) ** 3
  const s = (lightness - 0.0894841775 * a - 1.291485548 * b) ** 3
  return [
    4.0767416621 * l - 3.3077115913 * m + 0.2309699292 * s,
    -1.2684380046 * l + 2.6097574011 * m - 0.3413193965 * s,
    -0.0041960863 * l - 0.7034186147 * m + 1.707614701 * s,
  ].map((channel) => Math.min(1, Math.max(0, channel)))
}

function contrast(foreground: string, background: string): number {
  const luminance = (color: string): number => {
    const [r, g, b] = linearRgb(color)
    return 0.2126 * r + 0.7152 * g + 0.0722 * b
  }
  const [lighter, darker] = [luminance(foreground), luminance(background)].sort(
    (x, y) => y - x
  )
  return (lighter + 0.05) / (darker + 0.05)
}

// The theme colors badge text uses; Tailwind palette classes are checked by their authors.
const themeTextTokens = [
  ...new Set(
    Object.values(textColorMap).flatMap((classes) =>
      classes
        .split(' ')
        .filter((name) => name.startsWith('text-') && !/\d{2,3}$/.test(name))
        .map((name) => `--${name.slice('text-'.length)}`)
    )
  ),
]

// Theme colors that small text uses outside badges: --signal is the readable
// form of --primary (the auth page eyebrow), --success marks plan prices.
// --primary itself is a fill color and is not readable as dark-theme text.
const pageTextTokens = ['--signal', '--success']

describe('status badge text contrast', () => {
  const light = themeVariables(':root')
  const dark = themeVariables('.dark')
  const themes = { light: [light], dark: [dark, light] }

  for (const [theme, scopes] of Object.entries(themes)) {
    for (const surface of ['--card', '--background']) {
      test.each([...new Set([...themeTextTokens, ...pageTextTokens])])(
        `%s text is readable on ${surface} in the ${theme} theme`,
        (token) => {
          const ratio = contrast(
            resolveVariable(token, scopes),
            resolveVariable(surface, scopes)
          )

          expect(ratio).toBeGreaterThanOrEqual(MINIMUM_CONTRAST)
        }
      )
    }
  }
})

describe('theme token contrast', () => {
  const light = themeVariables(':root')
  const dark = themeVariables('.dark')
  const themes = { light: [light], dark: [dark, light] }

  // Foreground on the surface it is designed for. 4.5:1 for text, 3:1 for the
  // boundary that identifies a form control.
  const pairs: [string, string, number][] = [
    ['--foreground', '--background', 4.5],
    ['--foreground', '--card', 4.5],
    ['--muted-foreground', '--background', 4.5],
    ['--muted-foreground', '--card', 4.5],
    ['--muted-foreground', '--muted', 4.5],
    ['--subtle-foreground', '--background', 4.5],
    ['--subtle-foreground', '--card', 4.5],
    // The quiet line that replaces faded muted text also sits on raised fills.
    ['--subtle-foreground', '--muted', 4.5],
    ['--primary-foreground', '--primary', 4.5],
    ['--brand-foreground', '--brand', 4.5],
    ['--success', '--success-subtle', 4.5],
    ['--warning-text', '--warning-subtle', 4.5],
    ['--destructive', '--destructive-subtle', 4.5],
    ['--info', '--info-subtle', 4.5],
    ['--signal', '--brand-subtle', 4.5],
    ['--input', '--background', 3],
    ['--input', '--card', 3],
    // Dialogs, side panels and menus sit on --popover.
    ['--foreground', '--popover', 4.5],
    ['--muted-foreground', '--popover', 4.5],
    ['--subtle-foreground', '--popover', 4.5],
    ['--input', '--popover', 3],
    // Alerts put body text on the tinted surface of their tone.
    ['--foreground', '--info-subtle', 4.5],
    ['--muted-foreground', '--info-subtle', 4.5],
    ['--muted-foreground', '--success-subtle', 4.5],
    ['--muted-foreground', '--warning-subtle', 4.5],
    ['--muted-foreground', '--destructive-subtle', 4.5],
    // Code sits on the canvas, a panel, or the raised fill of a block.
    ...['--background', '--card', '--muted'].flatMap(
      (surface): [string, string, number][] => [
        ['--syntax-keyword', surface, 4.5],
        ['--syntax-string', surface, 4.5],
        ['--syntax-number', surface, 4.5],
        ['--syntax-link', surface, 4.5],
        ['--syntax-invalid', surface, 4.5],
      ]
    ),
  ]

  for (const [theme, scopes] of Object.entries(themes)) {
    test.each(pairs)(
      `%s on %s reaches %s:1 in the ${theme} theme`,
      (foreground, background, minimum) => {
        const ratio = contrast(
          resolveVariable(foreground, scopes),
          resolveVariable(background, scopes)
        )

        expect(ratio).toBeGreaterThanOrEqual(minimum)
      }
    )
  }
})
