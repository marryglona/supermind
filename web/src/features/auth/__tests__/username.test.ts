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

import { userFormSchema } from '@/features/users/lib/user-form'

import { registerFormSchema } from '../constants'

test.each([registerFormSchema, userFormSchema])(
  'account creation checks the trimmed username in Unicode characters',
  (schema) => {
    const credentials = {
      password: 'sample-password',
      confirmPassword: 'sample-password',
    }
    const username = '𐐀'.repeat(20)
    expect(
      schema.parse({ ...credentials, username: ` ${username} ` }).username
    ).toBe(username)
    const result = schema.safeParse({
      ...credentials,
      username: `${username}a`,
    })
    expect(result.error?.issues[0]).toMatchObject({
      path: ['username'],
      message: 'Username must be 20 characters or fewer',
    })
    expect(schema.safeParse({ ...credentials, username: '  ' }).success).toBe(
      false
    )
  }
)

test('the user form caps the display name and remark as the server does', () => {
  const user = { username: 'member' }
  expect(
    userFormSchema.safeParse({ ...user, display_name: 'Д'.repeat(20) }).success
  ).toBe(true)
  expect(
    userFormSchema.safeParse({ ...user, display_name: 'Д'.repeat(21) }).error
      ?.issues[0]
  ).toMatchObject({
    path: ['display_name'],
    message: 'Display name must be 20 characters or fewer',
  })
  expect(
    userFormSchema.safeParse({ ...user, remark: 'r'.repeat(255) }).success
  ).toBe(true)
  expect(
    userFormSchema.safeParse({ ...user, remark: 'r'.repeat(256) }).error
      ?.issues[0]
  ).toMatchObject({
    path: ['remark'],
    message: 'Remark must be 255 characters or fewer',
  })
})
