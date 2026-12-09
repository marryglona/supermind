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
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { buildApiParams, buildBaseParams } from '../utils'

const seconds = (date: Date): number => Math.floor(date.getTime() / 1000)

// A morning: nothing has happened yet today.
const NOW = new Date(2026, 11, 9, 8, 15)
const AN_HOUR_AHEAD = new Date(2026, 11, 9, 9, 15)

beforeEach(() => {
  vi.useFakeTimers({ toFake: ['Date'] })
  vi.setSystemTime(NOW)
})

afterEach(() => vi.useRealTimers())

describe('the range a log list opens on', () => {
  it('covers 24 hours for requests, so last night still shows in the morning', () => {
    const params = buildApiParams({
      page: 1,
      pageSize: 20,
      searchParams: {},
      isAdmin: false,
    })

    expect(params.start_timestamp).toBe(seconds(new Date(2026, 11, 8, 9, 15)))
    expect(params.end_timestamp).toBe(seconds(AN_HOUR_AHEAD))
  })

  it('keeps requests within a one-day limit while the page stays open', () => {
    const { start_timestamp: start = 0 } = buildApiParams({
      page: 1,
      pageSize: 20,
      searchParams: {},
      isAdmin: false,
    })

    // The server measures up to now, capped at the end it was sent.
    vi.setSystemTime(AN_HOUR_AHEAD)
    const elapsed = seconds(new Date()) - start

    expect(elapsed).toBeLessThanOrEqual(24 * 3600)
  })

  it('reaches back 7 days from midnight for tasks, which are rarer', () => {
    const params = buildBaseParams({
      page: 1,
      pageSize: 20,
      searchParams: {},
      logCategory: 'task',
    })

    expect(params.start_timestamp).toBe(seconds(new Date(2026, 11, 3)))
    expect(params.end_timestamp).toBe(seconds(AN_HOUR_AHEAD))
  })

  it('reaches back 7 days for drawings too, in milliseconds', () => {
    const params = buildBaseParams({
      page: 1,
      pageSize: 20,
      searchParams: {},
      logCategory: 'drawing',
    })

    expect(params.start_timestamp).toBe(new Date(2026, 11, 3).getTime())
    expect(params.end_timestamp).toBe(AN_HOUR_AHEAD.getTime())
  })

  it('keeps a range chosen in the address', () => {
    const startTime = new Date(2026, 10, 1).getTime()
    const endTime = new Date(2026, 10, 2).getTime()

    const params = buildApiParams({
      page: 1,
      pageSize: 20,
      searchParams: { startTime, endTime },
      isAdmin: false,
    })

    expect(params.start_timestamp).toBe(startTime / 1000)
    expect(params.end_timestamp).toBe(endTime / 1000)
  })
})
