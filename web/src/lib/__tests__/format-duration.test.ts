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

import { formatDurationMs, formatUseTime } from '../format'

test.each([
  ['en', 1.54, '1.5s'],
  ['ru', 1.54, '1,5 с'],
  ['en', 125, '2m 5s'],
  ['ru', 125, '2 мин 5 с'],
])('formatUseTime in %s writes %s seconds as %s', (locale, seconds, text) => {
  expect(formatUseTime(seconds, locale)).toBe(text)
})

test.each([
  ['en', 250, '250ms'],
  ['ru', 250, '250 мс'],
  ['ru', 0.2, '1 мс'],
  ['en', 1254, '1.25s'],
  ['ru', 1254, '1,25 с'],
])('formatDurationMs in %s writes %s ms as %s', (locale, ms, text) => {
  expect(formatDurationMs(ms, locale)).toBe(text)
})
