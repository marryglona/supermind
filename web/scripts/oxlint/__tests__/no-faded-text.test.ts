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
/* oxlint-disable project/no-faded-text -- the fixtures are the classes the rule reports */
import { spawnSync } from 'node:child_process'
import { mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { basename, dirname, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

import { afterAll, beforeAll, describe, expect, it } from 'vitest'

const cases = [
  ['muted-step', "const tone = 'text-muted-foreground/60 text-xs'", true],
  ['subtle-step', "const tone = 'text-subtle-foreground/80'", true],
  [
    'jsx-attribute',
    "const view = <span className='px-1 text-muted-foreground/40' />",
    true,
  ],
  ['hover-variant', "const tone = 'hover:text-muted-foreground/70'", true],
  [
    'template-literal',
    'const tone = `truncate ${size} text-muted-foreground/50`',
    true,
  ],
  ['important', "const tone = '!text-muted-foreground/60'", true],
  // An inactive control may fade: WCAG exempts it from contrast.
  [
    'disabled-variant',
    "const tone = 'disabled:text-muted-foreground/50 size-8'",
    false,
  ],
  [
    'group-disabled',
    "const tone = 'group-disabled:text-muted-foreground/40'",
    false,
  ],
  [
    'aria-disabled',
    "const tone = 'aria-disabled:text-muted-foreground/40'",
    false,
  ],
  // Fully hidden until hover is not faded text.
  [
    'hidden',
    "const tone = 'text-muted-foreground/0 group-hover:text-muted-foreground'",
    false,
  ],
  [
    'tokens',
    "const tone = 'text-subtle-foreground text-muted-foreground'",
    false,
  ],
  [
    'other-alpha',
    "const tone = 'bg-muted-foreground/10 border-muted-foreground/30'",
    false,
  ],
  ['prose', "const label = 'text-muted-foreground/60 is faded'", true],
] as const

type Diagnostic = { filename: string; code: string; severity: string }

let directory: string
let diagnostics: Diagnostic[]

beforeAll(() => {
  directory = mkdtempSync(join(tmpdir(), 'supermind-faded-text-lint-'))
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

describe('configured faded text lint rule', () => {
  it.each(cases)(
    '%s matches the expected lint result',
    (name, _code, faded) => {
      const errors = diagnostics.filter(
        (item) =>
          basename(item.filename) === `${name}.tsx` &&
          item.severity === 'error' &&
          item.code.includes('no-faded-text')
      )
      expect(errors).toHaveLength(faded ? 1 : 0)
    }
  )
})
