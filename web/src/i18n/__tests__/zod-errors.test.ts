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
import { createInstance } from 'i18next'
import { expect, test } from 'vitest'
import { z } from 'zod'

import ru from '../locales/ru.json'
import { zodLocaleError } from '../zod-errors'

const i18n = createInstance()
await i18n.init({
  lng: 'ru',
  resources: { ru },
  interpolation: { escapeValue: false },
})
const error = zodLocaleError(i18n.t.bind(i18n))

const message = (schema: z.ZodType, value: unknown) =>
  schema.safeParse(value, { error }).error?.issues[0]?.message

test('names a rule without a message of its own in the interface language', () => {
  expect(message(z.coerce.number().min(0), -1)).toBe('Не меньше 0')
  expect(message(z.coerce.number().max(100), 150)).toBe('Не больше 100')
  expect(message(z.coerce.number().positive(), 0)).toBe('Больше 0')
  expect(message(z.coerce.number(), 'abc')).toBe('Введите число')
  expect(message(z.coerce.number().int(), 1.5)).toBe('Введите целое число')
  expect(message(z.string().min(1), '')).toBe('Это поле обязательно')
  expect(message(z.string().min(3), 'a')).toBe('Не короче 3 символов')
  expect(message(z.string().max(2), 'abc')).toBe('Не длиннее 2 символов')
})

test("keeps a schema's own message and zod's text for other issues", () => {
  expect(message(z.number().min(1, 'Own message'), 0)).toBe('Own message')
  expect(message(z.enum(['a', 'b']), 'c')).toBe(
    'Invalid option: expected one of "a"|"b"'
  )
})
