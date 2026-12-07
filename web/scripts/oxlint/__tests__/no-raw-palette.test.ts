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
/* oxlint-disable project/no-raw-palette -- the fixtures are the classes the rule reports */
import { spawnSync } from 'node:child_process'
import { mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { basename, dirname, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

import { afterAll, beforeAll, describe, expect, it } from 'vitest'

const cases = [
  ['text-class', "const tone = 'text-emerald-600'", true],
  ['jsx-attribute', "const view = <div className='bg-red-500/10 p-2' />", true],
  [
    'dark-variant',
    "const tone = cn('p-2', active && 'dark:border-amber-500/40')",
    true,
  ],
  ['hover-variant', "const tone = 'hover:text-rose-600 underline'", true],
  ['side-border', "const tone = 'border-l-blue-500 border-l-2'", true],
  ['template-literal', 'const tone = `rounded ${shape} ring-sky-500`', true],
  ['arbitrary-variant', "const tone = '[&>svg]:text-amber-600'", true],
  ['important', "const tone = '!text-red-600'", true],
  // One report per string, however many palette classes it holds.
  ['several-classes', "const tone = 'bg-red-50 text-red-700'", true],
  [
    'semantic-tokens',
    "const tone = 'text-success bg-chart-4/12 border-border-strong'",
    false,
  ],
  ['type-and-size', "const tone = 'text-2xs size-4 from-muted/20'", false],
  ['layout-numbers', "const tone = 'grid-cols-12 gap-500 z-50'", false],
  ['colour-name-in-prose', "const label = 'gray-500 is a colour name'", false],
  [
    'status-token-shade',
    "const tone = 'bg-destructive/10 text-warning-text'",
    false,
  ],
] as const

type Diagnostic = { filename: string; code: string; severity: string }

let directory: string
let diagnostics: Diagnostic[]

beforeAll(() => {
  directory = mkdtempSync(join(tmpdir(), 'supermind-palette-lint-'))
  for (const [name, code] of cases) {
    writeFileSync(join(directory, `${name}.tsx`), code)
  }
  const root = resolve(dirname(fileURLToPath(import.meta.url)), '../../..')
  const result = spawnSync(
    process.execPath,
    [
      join(root, 'node_modules/oxlint/bin/oxlint'),
      '-c',
      join(root, '.oxlintrc.json'),
      '--format',
      'json',
      directory,
    ],
    { cwd: root, encoding: 'utf8' }
  )
  expect(result.error).toBeUndefined()
  expect([0, 1], result.stderr).toContain(result.status)
  diagnostics = JSON.parse(result.stdout).diagnostics
})

afterAll(() => {
  if (directory) rmSync(directory, { recursive: true, force: true })
})

describe('configured raw palette lint rule', () => {
  it.each(cases)('%s matches the expected lint result', (name, _code, raw) => {
    const errors = diagnostics.filter(
      (item) =>
        basename(item.filename) === `${name}.tsx` &&
        item.severity === 'error' &&
        item.code.includes('no-raw-palette')
    )
    expect(errors).toHaveLength(raw ? 1 : 0)
  })
})
