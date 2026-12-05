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
import { act, render, screen } from '@testing-library/react'
import { toast } from 'sonner'
import { afterEach, beforeEach, expect, test, vi } from 'vitest'

import { api } from '@/lib/api'

import type { LogCleanupTask } from '../../types'
import { HistoryLogCleanup } from '../history-log-cleanup'

const TASK_URL = '/api/system-task/cleanup-1'

function makeTask(
  status: LogCleanupTask['status'],
  overrides: Partial<LogCleanupTask> = {}
): LogCleanupTask {
  return {
    id: 1,
    task_id: 'cleanup-1',
    type: 'log_cleanup',
    status,
    state: { total: 10, processed: 5, progress: 50 },
    created_at: 0,
    updated_at: 0,
    ...overrides,
  } as LogCleanupTask
}

let taskReplies: Array<(task: LogCleanupTask) => void>

function countTaskRequests(): number {
  return vi.mocked(api.get).mock.calls.filter(([url]) => url === TASK_URL)
    .length
}

async function renderRunningCleanup() {
  render(<HistoryLogCleanup />)
  expect(await screen.findByText('Log cleanup progress')).toBeInTheDocument()
}

async function advancePolling(ms: number) {
  await act(async () => {
    await vi.advanceTimersByTimeAsync(ms)
  })
}

beforeEach(() => {
  vi.useFakeTimers({ shouldAdvanceTime: true })
  taskReplies = []
  vi.spyOn(api, 'get').mockImplementation((url) => {
    if (url === TASK_URL) {
      return new Promise((resolve) => {
        taskReplies.push((task) =>
          resolve({ data: { success: true, data: task } })
        )
      })
    }
    return Promise.resolve({
      data: { success: true, data: makeTask('running') },
    })
  })
})

afterEach(() => {
  vi.useRealTimers()
  vi.restoreAllMocks()
})

test('announces a finished cleanup once when slow poll replies overlap', async () => {
  const success = vi.spyOn(toast, 'success')
  await renderRunningCleanup()

  // Each reply takes longer than the poll interval.
  await advancePolling(3000)
  await act(async () => {
    for (const reply of taskReplies) {
      reply(makeTask('succeeded', { result: { deleted_count: 10 } }))
    }
  })
  await advancePolling(3000)

  expect(success).toHaveBeenCalledTimes(1)
  expect(success).toHaveBeenCalledWith('10 log entries removed.')
})

test('reports a failed cleanup once and stops polling', async () => {
  const error = vi.spyOn(toast, 'error')
  await renderRunningCleanup()

  await advancePolling(2000)
  await act(async () => {
    for (const reply of taskReplies) {
      reply(makeTask('failed', { error: 'database is locked' }))
    }
  })
  const requestsAtFailure = countTaskRequests()
  await advancePolling(5000)

  expect(countTaskRequests()).toBe(requestsAtFailure)
  expect(error).toHaveBeenCalledTimes(1)
  expect(screen.getByText('database is locked')).toBeInTheDocument()
})
