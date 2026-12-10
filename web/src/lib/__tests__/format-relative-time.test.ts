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
import { afterEach, beforeEach, expect, test, vi } from 'vitest'

import { toIntlLocale } from '@/i18n/languages'

import { formatTimestampRelative, isJustNow } from '../format'

const NOW_SECONDS = 1_765_300_000
const HOUR = 3600

beforeEach(() => {
  vi.useFakeTimers()
  vi.setSystemTime(NOW_SECONDS * 1000)
})

afterEach(() => {
  vi.useRealTimers()
})

test.each([
  ['en', '9 hr. ago'],
  ['ru', '9 ч назад'],
  ['not a language', '9 hr. ago'],
])(
  'formatTimestampRelative in the short style in %s writes 9 hours ago as %s',
  (language, expected) => {
    expect(
      formatTimestampRelative(
        NOW_SECONDS - 9 * HOUR,
        'seconds',
        toIntlLocale(language),
        'short'
      )
    ).toBe(expected)
  }
)

test('formatTimestampRelative in the short style writes a time to come in Russian with «через»', () => {
  expect(
    formatTimestampRelative(NOW_SECONDS + 2 * HOUR, 'seconds', 'ru', 'short')
  ).toBe('через 2 ч')
})

test.each([
  ['en', '9 hours ago'],
  ['ru', '9 часов назад'],
])(
  'formatTimestampRelative keeps the long style by default in %s',
  (language, expected) => {
    expect(
      formatTimestampRelative(NOW_SECONDS - 9 * HOUR, 'seconds', language)
    ).toBe(expected)
  }
)

test.each([
  ['the same moment', 0, true],
  ['59.999 seconds before', 59_999, true],
  ['a minute before', 60_000, false],
  ['a second after', -1000, false],
])('isJustNow is %s → %s', (_case, msBefore, expected) => {
  const now = NOW_SECONDS * 1000
  expect(isJustNow(now - msBefore, now)).toBe(expected)
})
