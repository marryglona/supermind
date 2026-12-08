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

import { formatUptime } from '../format'

const DAY = 86400
const HOUR = 3600
const MINUTE = 60

test.each([
  ['en', '3d 4h'],
  ['ru', '3 д. 4 ч'],
  ['not a language', '3d 4h'],
])('formatUptime in %s writes 3 days 4 hours as %s', (language, expected) => {
  expect(
    formatUptime(3 * DAY + 4 * HOUR + 5 * MINUTE, toIntlLocale(language))
  ).toBe(expected)
})

test('formatUptime starts at the largest unit that is not zero', () => {
  expect(formatUptime(4 * HOUR + 12 * MINUTE, 'en')).toBe('4h 12m')
  expect(formatUptime(12 * MINUTE + 59, 'en')).toBe('12m')
})

test('formatUptime leaves out a second unit that is zero', () => {
  expect(formatUptime(3 * DAY + 5 * MINUTE, 'en')).toBe('3d')
})

test('formatUptime reads under a minute, or a clock behind the server, as 0m', () => {
  expect(formatUptime(42, 'en')).toBe('0m')
  expect(formatUptime(-30, 'en')).toBe('0m')
})

test('formatUptime down to seconds keeps short durations readable', () => {
  expect(formatUptime(45, 'en', 'second')).toBe('45s')
  expect(formatUptime(2 * MINUTE + 5, 'en', 'second')).toBe('2m 5s')
  expect(formatUptime(5 * HOUR + 30, 'en', 'second')).toBe('5h')
  expect(formatUptime(2 * MINUTE + 5, 'ru', 'second')).toBe('2 мин 5 с')
})
