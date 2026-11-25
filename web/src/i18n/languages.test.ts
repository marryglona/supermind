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
import { describe, expect, test } from 'vitest'

import { normalizeInterfaceLanguage, toIntlLocale } from './languages'

describe('normalizeInterfaceLanguage', () => {
  test('keeps the supported interface languages', () => {
    expect(normalizeInterfaceLanguage('en')).toBe('en')
    expect(normalizeInterfaceLanguage('ru')).toBe('ru')
    expect(normalizeInterfaceLanguage(' RU ')).toBe('ru')
  })

  test('falls back to English for missing, retired, or unknown languages', () => {
    expect(normalizeInterfaceLanguage()).toBe('en')
    expect(normalizeInterfaceLanguage('')).toBe('en')
    expect(normalizeInterfaceLanguage('zhCN')).toBe('en')
    expect(normalizeInterfaceLanguage('zh-TW')).toBe('en')
    expect(normalizeInterfaceLanguage('fr')).toBe('en')
  })
})

describe('toIntlLocale', () => {
  test('returns canonical BCP-47 tags for the interface languages', () => {
    expect(toIntlLocale('en')).toBe('en')
    expect(toIntlLocale('ru')).toBe('ru')
  })

  test('returns undefined for missing or invalid tags', () => {
    expect(toIntlLocale()).toBeUndefined()
    expect(toIntlLocale('zhCN')).toBeUndefined()
  })
})
