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
import type { TFunction } from 'i18next'
import { describe, expect, test } from 'vitest'

import { getRedemptionFormSchema } from '../redemption-form'

const t = ((key: string) => key) as unknown as TFunction

function parse(amount: number) {
  return getRedemptionFormSchema(t).safeParse({
    name: 'Promo',
    quota_dollars: amount,
    expired_time: null,
    count: 1,
  })
}

// The server refuses a code that adds nothing ("Redemption quota must be
// positive" in controller/redemption.go), so the form stops it first.
describe('redemption code amount', () => {
  test.each([0, -1])('rejects %s with the amount message', (amount) => {
    const result = parse(amount)

    expect(result.success).toBe(false)
    expect(result.error?.issues).toEqual([
      expect.objectContaining({
        path: ['quota_dollars'],
        message: 'Amount must be greater than 0',
      }),
    ])
  })

  test('accepts a positive amount', () => {
    expect(parse(0.5).success).toBe(true)
  })
})

// The server trims the name and allows 1 to 20 characters.
describe('redemption code name', () => {
  const parseName = (name: string) =>
    getRedemptionFormSchema(t).safeParse({
      name,
      quota_dollars: 1,
      expired_time: null,
      count: 1,
    })

  test('rejects a blank name', () => {
    expect(parseName('   ').success).toBe(false)
  })

  test('trims the name and counts characters, not UTF-16 units', () => {
    expect(parseName('  Promo  ').data?.name).toBe('Promo')
    expect(parseName('🎁'.repeat(20)).success).toBe(true)
    expect(parseName('я'.repeat(21)).success).toBe(false)
  })
})
