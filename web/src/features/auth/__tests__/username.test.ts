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
      username: username + 'a',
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
