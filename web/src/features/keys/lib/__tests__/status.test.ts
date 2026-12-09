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
import { describe, expect, it } from 'vitest'

import { API_KEY_STATUS } from '../../constants'
import { getEffectiveApiKeyStatus, isApiKeyExpired } from '../status'

// 2023-11-14 22:13:20 UTC, on a whole second.
const NOW_SECONDS = 1_700_000_000
const NOW = NOW_SECONDS * 1000 + 500

const enabledKey = {
  status: API_KEY_STATUS.ENABLED,
  expired_time: -1,
  unlimited_quota: false,
  remain_quota: 1000,
}

describe('isApiKeyExpired', () => {
  it('never expires a key without an expiry', () => {
    expect(isApiKeyExpired(-1, NOW)).toBe(false)
  })

  it('expires a key once the second after its expiry starts, as the server does', () => {
    expect(isApiKeyExpired(NOW_SECONDS, NOW)).toBe(false)
    expect(isApiKeyExpired(NOW_SECONDS - 1, NOW)).toBe(true)
  })
})

describe('getEffectiveApiKeyStatus', () => {
  it('keeps an enabled key that is in date and has quota enabled', () => {
    expect(getEffectiveApiKeyStatus(enabledKey, NOW)).toBe(
      API_KEY_STATUS.ENABLED
    )
  })

  it('reads an enabled key past its expiry as expired', () => {
    expect(
      getEffectiveApiKeyStatus(
        { ...enabledKey, expired_time: NOW_SECONDS - 60 },
        NOW
      )
    ).toBe(API_KEY_STATUS.EXPIRED)
  })

  it('reads an enabled key with no quota left as exhausted', () => {
    expect(
      getEffectiveApiKeyStatus({ ...enabledKey, remain_quota: 0 }, NOW)
    ).toBe(API_KEY_STATUS.EXHAUSTED)
  })

  it('keeps an unlimited key with no quota left enabled', () => {
    expect(
      getEffectiveApiKeyStatus(
        { ...enabledKey, unlimited_quota: true, remain_quota: 0 },
        NOW
      )
    ).toBe(API_KEY_STATUS.ENABLED)
  })

  it('names expiry before quota when both stop a key, as the server checks them', () => {
    expect(
      getEffectiveApiKeyStatus(
        { ...enabledKey, expired_time: NOW_SECONDS - 60, remain_quota: 0 },
        NOW
      )
    ).toBe(API_KEY_STATUS.EXPIRED)
  })

  it('keeps the status the server stored for a key that is not enabled', () => {
    expect(
      getEffectiveApiKeyStatus(
        {
          ...enabledKey,
          status: API_KEY_STATUS.DISABLED,
          expired_time: NOW_SECONDS - 60,
        },
        NOW
      )
    ).toBe(API_KEY_STATUS.DISABLED)
  })
})
