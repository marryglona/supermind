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
import {
  mkdirSync,
  mkdtempSync,
  readdirSync,
  readFileSync,
  rmSync,
  statSync,
  writeFileSync,
} from 'node:fs'
import { tmpdir } from 'node:os'
import { dirname, join, relative } from 'node:path'

const mode = process.argv[2]

if (mode !== '--check' && mode !== '--write') {
  console.error(
    'Usage: node scripts/format-with-protected-headers.mjs --check|--write'
  )
  process.exit(2)
}

const root = process.cwd()
const excludedDirs = new Set([
  '.git',
  '.tanstack',
  'build',
  'coverage',
  'dist',
  'node_modules',
])
const headerExtensions = new Set([
  '.cjs',
  '.cts',
  '.js',
  '.jsx',
  '.mjs',
  '.mts',
  '.ts',
  '.tsx',
])
const protectedHeaderPattern =
  /^\/\*\nCopyright \(C\)[\s\S]*?SuperMind[\s\S]*?\*\/\n+/

function extensionOf(path) {
  const index = path.lastIndexOf('.')
  return index === -1 ? '' : path.slice(index)
}

function walk(dir, files = []) {
  for (const entry of readdirSync(dir, { withFileTypes: true })) {
    if (entry.isDirectory()) {
      if (!excludedDirs.has(entry.name)) {
        walk(join(dir, entry.name), files)
      }
      continue
    }

    if (entry.isFile()) {
      files.push(join(dir, entry.name))
    }
  }

  return files
}

function stripProtectedHeaders(files, headers) {
  for (const file of files) {
    if (!headerExtensions.has(extensionOf(file))) {
      continue
    }

    const content = readFileSync(file, 'utf8')
    const match = content.match(protectedHeaderPattern)
    if (!match) {
      continue
    }

    headers.set(file, match[0])
    writeFileSync(file, content.slice(match[0].length))
  }
}

function restoreProtectedHeaders(headers) {
  for (const [file, header] of headers) {
    const content = readFileSync(file, 'utf8').replace(/^\n+/, '')
    if (!content.startsWith(header)) {
      writeFileSync(file, header + content)
    }
  }
}

const files = walk(root).filter(
  (file) => statSync(file).size < 10 * 1024 * 1024
)
const checking = mode === '--check'
const workingRoot = checking
  ? mkdtempSync(join(tmpdir(), 'supermind-format-check-'))
  : root

try {
  const before = new Map()
  let workingFiles = files
  if (checking) {
    workingFiles = files.map((file) => {
      const copy = join(workingRoot, relative(root, file))
      const content = readFileSync(file)
      mkdirSync(dirname(copy), { recursive: true })
      writeFileSync(copy, content)
      before.set(copy, content)
      return copy
    })
  }

  const headers = new Map()
  try {
    stripProtectedHeaders(workingFiles, headers)
    const result = spawnSync(
      'oxfmt',
      ['-c', '.oxfmtrc.json', '--ignore-path', '.gitignore', '--write', '.'],
      { cwd: workingRoot, stdio: 'inherit' }
    )
    process.exitCode = result.status ?? 1
  } finally {
    restoreProtectedHeaders(headers)
  }

  if (checking && process.exitCode === 0) {
    const changed = []
    for (const [file, content] of before) {
      if (!readFileSync(file).equals(content)) {
        changed.push(relative(workingRoot, file))
      }
    }
    if (changed.length > 0) {
      console.error('Format issues found in protected-header-safe check:')
      for (const file of changed) {
        console.error(file)
      }
      process.exitCode = 1
    }
  }
} finally {
  if (checking) {
    rmSync(workingRoot, { recursive: true, force: true })
  }
}
