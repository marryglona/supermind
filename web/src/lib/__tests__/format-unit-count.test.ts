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
import { expect, test } from 'vitest'

import { toIntlLocale } from '@/i18n/languages'

import { formatUnitCount } from '../format'

test.each([
  ['en', 1, '1 day'],
  ['en', 5, '5 days'],
  ['ru', 1, '1 день'],
  ['ru', 3, '3 дня'],
  ['ru', 5, '5 дней'],
  ['ru', 21, '21 день'],
  ['not a language', 5, '5 days'],
])(
  'formatUnitCount in %s puts the noun in the form %i takes',
  (language, value, expected) => {
    expect(formatUnitCount(value, 'day', toIntlLocale(language))).toBe(expected)
  }
)

test('formatUnitCount groups large counts and drops fractions', () => {
  expect(formatUnitCount(3600, 'second', 'en')).toBe('3,600 seconds')
  expect(formatUnitCount(2.7, 'month', 'en')).toBe('3 months')
})
