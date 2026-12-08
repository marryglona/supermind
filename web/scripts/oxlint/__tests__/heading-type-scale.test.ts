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
/* oxlint-disable project/heading-type-scale -- the fixtures are the headings the rule reports */
import { spawnSync } from 'node:child_process'
import { mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { basename, dirname, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

import { afterAll, beforeAll, describe, expect, it } from 'vitest'

const cases = [
  [
    'body-font',
    "const view = <h3 className='text-sm font-medium'>Rules</h3>",
    true,
  ],
  [
    'large-body-font',
    "const view = <h2 className='text-lg font-semibold'>Gateway</h2>",
    true,
  ],
  [
    'weight-only',
    "const view = <h4 className='font-medium'>Disk cache</h4>",
    true,
  ],
  [
    'cn-call',
    "const view = <h3 className={cn('text-base font-semibold', open && 'mb-2')}>Sessions</h3>",
    true,
  ],
  [
    'template-literal',
    'const view = <h3 className={`text-sm font-semibold ${gap}`}>Models</h3>',
    true,
  ],
  [
    'block-title',
    "const view = <h3 className='text-title font-medium'>Gateway</h3>",
    false,
  ],
  [
    'subsection',
    "const view = <h4 className='text-ui font-semibold'>Disk cache</h4>",
    false,
  ],
  [
    'data-heading',
    "const view = <h3 className='font-mono text-sm font-semibold'>gpt-4o</h3>",
    false,
  ],
  [
    'uppercase-caption',
    "const view = <h3 className='text-muted-foreground text-xs font-semibold uppercase'>Core</h3>",
    false,
  ],
  [
    'small-caption',
    "const view = <h3 className='text-muted-foreground text-xs font-medium'>Field</h3>",
    false,
  ],
  // The page title and generated markdown are outside the rule.
  [
    'page-title',
    "const view = <h1 className='text-3xl font-semibold'>Terms</h1>",
    false,
  ],
  ['variable', 'const view = <h2 className={className}>{children}</h2>', false],
  ['unstyled', "const view = <h3 className='mb-2'>Notes</h3>", false],
  [
    'other-element',
    "const view = <p className='text-sm font-medium'>Label</p>",
    false,
  ],
] as const

type Diagnostic = { filename: string; code: string; severity: string }

let directory: string
let diagnostics: Diagnostic[]

beforeAll(() => {
  directory = mkdtempSync(join(tmpdir(), 'supermind-heading-scale-lint-'))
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

describe('configured heading type scale lint rule', () => {
  it.each(cases)(
    '%s matches the expected lint result',
    (name, _code, reported) => {
      const errors = diagnostics.filter(
        (item) =>
          basename(item.filename) === `${name}.tsx` &&
          item.severity === 'error' &&
          item.code.includes('heading-type-scale')
      )
      expect(errors).toHaveLength(reported ? 1 : 0)
    }
  )
})
