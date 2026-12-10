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
import { readdirSync, readFileSync } from 'node:fs'
import { join, relative, resolve } from 'node:path'

import { expect, test } from 'vitest'

const SRC = resolve(import.meta.dirname, '../..')

function sourceFiles(directory: string): string[] {
  return readdirSync(directory, { withFileTypes: true }).flatMap((entry) => {
    const path = join(directory, entry.name)
    if (entry.isDirectory()) {
      return entry.name === '__tests__' ? [] : sourceFiles(path)
    }
    return /\.tsx?$/.test(entry.name) ? [path] : []
  })
}

const sources = sourceFiles(SRC).map((path) => ({
  path: relative(SRC, path),
  lines: readFileSync(path, 'utf8').split('\n'),
}))

function offences(pattern: RegExp, skip?: (path: string) => boolean): string[] {
  return sources.flatMap((source) =>
    skip?.(source.path)
      ? []
      : source.lines.flatMap((line, index) =>
          pattern.test(line) ? [`${source.path}:${index + 1}`] : []
        )
  )
}

// --warning is a fill: on a light surface it reaches 2.2:1, under both the
// 4.5:1 text and the 3:1 icon minimum. --warning-text is the readable pair.
test('warning text and icons use the readable warning token', () => {
  expect(offences(/(^|[^\w-])text-warning(?![\w-])/)).toEqual([])
})

// Focus is drawn by the focus-ring and focus-field utilities, which the
// primitives carry. A ring written by hand drifts from them.
test('feature code leaves the focus indicator to the shared utilities', () => {
  const primitives = (path: string) => path.startsWith('components/ui/')
  expect(
    offences(
      /focus(-visible|-within)?:!?ring-|focus(-visible)?:!?outline-(none|hidden)|(^|[^\w-])ring-ring(?![\w-])/,
      primitives
    )
  ).toEqual([])
})
