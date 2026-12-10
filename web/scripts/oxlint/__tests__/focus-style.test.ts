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
import { spawnSync } from 'node:child_process'
import { mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { basename, dirname, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

import { afterAll, beforeAll, describe, expect, it } from 'vitest'

// Each fixture is one file; true when the rule must report it.
const cases = [
  ['bare-button', "const view = <button type='button'>Go</button>", true],
  ['no-focus', "const view = <button className='flex items-center' />", true],
  [
    'outline-none',
    "const view = <button className='rounded outline-none' />",
    true,
  ],
  [
    'conditional-without-focus',
    "const view = <button className={cn('flex', open && 'bg-muted')} />",
    true,
  ],
  [
    'tab-index',
    "const view = <span tabIndex={0} className='truncate' />",
    true,
  ],
  [
    'tab-index-string',
    "const view = <div tabIndex='0' className='p-2' />",
    true,
  ],
  ['focus-ring', "const view = <button className='focus-ring flex' />", false],
  ['focus-field', "const view = <button className='h-8 focus-field' />", false],
  [
    'focus-ring-with-offset',
    "const view = <button className='focus-ring focus-visible:-outline-offset-2' />",
    false,
  ],
  [
    'focus-in-one-branch',
    "const view = <button className={cn('flex', open ? 'focus-ring' : 'bg-muted')} />",
    true,
  ],
  [
    'focus-when-open',
    "const view = <button className={cn('flex', open && 'focus-ring')} />",
    true,
  ],
  // Only the two shared utilities count, not any focus-visible variant.
  [
    'focus-visible-outline-none',
    "const view = <button className='focus-visible:outline-none' />",
    true,
  ],
  [
    'conditional-tab-index',
    "const view = <div tabIndex={open ? 0 : -1} className='p-2' />",
    true,
  ],
  [
    'button-variable-tab-index',
    "const view = <button tabIndex={index} className='flex' />",
    true,
  ],
  // Only components that draw the ring themselves take it over.
  [
    'render-prop-other-owner',
    "const view = <PopoverTrigger render={<button className='flex' />} />",
    true,
  ],
  [
    'focus-in-every-branch',
    "const view = <button className={cn('flex', open ? 'focus-ring' : 'focus-ring bg-muted')} />",
    false,
  ],
  // A class list built from a variable is not judged.
  [
    'variable',
    "const view = <button className={cn(FIELD_SURFACE, 'flex')} />",
    false,
  ],
  [
    'out-of-tab-order',
    "const view = <button tabIndex={-1} className='flex' />",
    false,
  ],
  // The primitive given the element in `render` brings the focus style.
  [
    'render-prop',
    "const view = <TooltipTrigger render={<time tabIndex={0} className='block' />} />",
    false,
  ],
  ['component', "const view = <Button className='flex' />", false],
  ['not-focusable', "const view = <div className='flex' />", false],
] as const

type Diagnostic = { filename: string; code: string; severity: string }

let directory: string
let diagnostics: Diagnostic[]

beforeAll(() => {
  directory = mkdtempSync(join(tmpdir(), 'supermind-focus-style-lint-'))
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

describe('configured focus style lint rule', () => {
  it.each(cases)(
    '%s matches the expected lint result',
    (name, _code, reported) => {
      const errors = diagnostics.filter(
        (item) =>
          basename(item.filename) === `${name}.tsx` &&
          item.severity === 'error' &&
          item.code.includes('focus-style')
      )
      expect(errors).toHaveLength(reported ? 1 : 0)
    }
  )
})
