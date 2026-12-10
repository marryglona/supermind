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
import { readdirSync, readFileSync, statSync } from 'node:fs'
import { join, relative, resolve } from 'node:path'

import { expect, test } from 'vitest'

import en from '../locales/en.json'
import ru from '../locales/ru.json'

const SRC = resolve(import.meta.dirname, '../..')

// Admin screens that show or take money. "Quota" is the gateway's internal
// billing unit (docs/translation-glossary.md): these screens name the money
// balance, amount, spend or plan allowance, and say "quota units" only where
// a field is entered in that unit.
const ADMIN_MONEY_SCREENS = [
  'features/users',
  'features/subscriptions',
  'features/redemption-codes',
  'features/usage-logs/audit',
  'features/usage-logs/components/dialogs',
  'features/usage-logs/lib/quota-audit-operation.ts',
  'features/usage-logs/lib/format.ts',
  'features/system-settings/billing',
  'features/system-settings/general/quota-settings-section.tsx',
  'features/system-settings/general/checkin-settings-section.tsx',
  'features/system-settings/content/faq-section.tsx',
  'features/system-settings/integrations/creem-product-dialog.tsx',
  'features/system-settings/integrations/creem-products-visual-editor.tsx',
  'features/system-settings/maintenance/log-settings-section.tsx',
  'features/channels/components/dialogs/copy-channel-dialog.tsx',
  'features/wallet/components/dialogs/billing-history-dialog.tsx',
]

// Events about the unit itself, not about money.
const INTERNAL_UNIT_KEYS = new Set([
  'Quota clamped',
  'Quota saturation protection triggered',
])

const BILLING_WORD = { en: /quota/i, ru: /квот/i }
const UNIT_NAME = { en: /quota units/g, ru: /единицах квоты/g }
// Variable names such as {{quota}} are not shown.
const INTERPOLATION = /\{\{[^}]*\}\}/g

function sourceFiles(path: string): string[] {
  if (!statSync(path).isDirectory()) return [path]
  return readdirSync(path, { withFileTypes: true }).flatMap((entry) =>
    entry.name === '__tests__'
      ? []
      : sourceFiles(join(path, entry.name)).filter((file) =>
          /(?<!\.test)\.tsx?$/.test(file)
        )
  )
}

// Every quoted string literal of a file.
function literals(file: string): string[] {
  const text = readFileSync(file, 'utf8')
  return [...text.matchAll(/'((?:[^'\\\n]|\\.)*)'|"((?:[^"\\\n]|\\.)*)"/g)].map(
    (match) => (match[1] ?? match[2]).replaceAll(/\\(['"])/g, '$1')
  )
}

// The translation keys a screen passes to t() directly and those it keeps
// in maps.
function translationKeys(file: string): string[] {
  return literals(file).filter((key) => Object.hasOwn(en.translation, key))
}

function screenFiles(): string[] {
  return ADMIN_MONEY_SCREENS.flatMap((screen) => sourceFiles(join(SRC, screen)))
}

test.each(['en', 'ru'] as const)(
  'admin money screens name money without the billing unit (%s)',
  (lng) => {
    const translation: Record<string, string> = (lng === 'en' ? en : ru)
      .translation
    const offences = screenFiles().flatMap((file) =>
      translationKeys(file)
        .filter((key) => !INTERNAL_UNIT_KEYS.has(key))
        .filter((key) =>
          BILLING_WORD[lng].test(
            translation[key]
              .replaceAll(INTERPOLATION, '')
              .replaceAll(UNIT_NAME[lng], '')
          )
        )
        .map((key) => `${relative(SRC, file)}: ${key}`)
    )
    expect(offences).toEqual([])
  }
)

// Text about quota that is no translation key, such as a validation message,
// would show in English in both languages and escape the check above.
test('admin money screens show no quota text outside the translations', () => {
  const offences = screenFiles().flatMap((file) =>
    literals(file)
      .filter((text) => /\s/.test(text) && BILLING_WORD.en.test(text))
      .filter((text) => !Object.hasOwn(en.translation, text))
      .map((text) => `${relative(SRC, file)}: ${text}`)
  )
  expect(offences).toEqual([])
})
