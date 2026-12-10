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
import { AxiosError, type AxiosResponse } from 'axios'
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest'

import { getServerErrorMessage } from '@/lib/server-error-message'

import type {
  Message,
  SavedConversation,
  SavedConversationInput,
} from '../../../types'
import type { SaveIssue } from '../conversation-errors'
import { createConversationSaver } from '../conversation-saver'

const DELAY = 500

function messages(...contents: string[]): Message[] {
  return contents.map((content, index) => ({
    key: `m${index}`,
    from: index % 2 === 0 ? 'user' : 'assistant',
    versions: [{ id: `v${index}`, content }],
    status: 'complete',
  }))
}

// As axios rejects a refused request: axios's own code on the error, the
// server's code in the body.
function serverError(status: number, code: string) {
  return new AxiosError(
    `Request failed with status code ${status}`,
    'ERR_BAD_REQUEST',
    undefined,
    undefined,
    {
      status,
      data: { success: false, code, message: `${code} text` },
    } as AxiosResponse
  )
}

function saved(id: number, revision: number, title = ''): SavedConversation {
  return { id, title, revision, created_at: 1, updated_at: revision }
}

function setup(id: number | null = null, revision = 0) {
  const create =
    vi.fn<(input: SavedConversationInput) => Promise<SavedConversation>>()
  const update =
    vi.fn<
      (
        id: number,
        revision: number,
        input: SavedConversationInput
      ) => Promise<SavedConversation>
    >()
  const onSaved = vi.fn<(conversation: SavedConversation) => void>()
  const issues: (SaveIssue | null)[] = []
  const saver = createConversationSaver({
    id,
    revision,
    create,
    update,
    onSaved,
    onIssue: (issue) => issues.push(issue),
    delayMs: DELAY,
  })
  return { saver, create, update, onSaved, issues }
}

beforeEach(() => {
  vi.useFakeTimers()
})

afterEach(() => {
  vi.useRealTimers()
})

describe('createConversationSaver', () => {
  test('creates the conversation after a quiet period, then saves over its revision', async () => {
    const { saver, create, update, onSaved } = setup()
    create.mockResolvedValue(saved(7, 1, 'Hello'))
    update.mockResolvedValue(saved(7, 2, 'Hello'))

    saver.schedule(messages('Hello'))
    saver.schedule(messages('Hello', 'Hi'))
    await vi.advanceTimersByTimeAsync(DELAY - 1)
    expect(create).not.toHaveBeenCalled()
    await vi.advanceTimersByTimeAsync(1)

    expect(create).toHaveBeenCalledTimes(1)
    expect(create.mock.calls[0][0].title).toBe('Hello')
    expect(create.mock.calls[0][0].messages).toHaveLength(2)

    saver.schedule(messages('Hello', 'Hi', 'More'))
    await vi.advanceTimersByTimeAsync(DELAY)

    expect(update).toHaveBeenCalledWith(7, 1, expect.anything())
    expect(onSaved.mock.calls.map(([item]) => item.revision)).toEqual([1, 2])
  })

  test('a change made while a save is sent goes out after it, with the new revision', async () => {
    const { saver, update } = setup(7, 3)
    let finishFirst: (value: SavedConversation) => void = () => undefined
    update
      .mockImplementationOnce(
        () => new Promise((resolve) => (finishFirst = resolve))
      )
      .mockResolvedValueOnce(saved(7, 5))

    saver.schedule(messages('a'))
    await vi.advanceTimersByTimeAsync(DELAY)
    saver.schedule(messages('a', 'b'))
    await vi.advanceTimersByTimeAsync(DELAY)
    expect(update).toHaveBeenCalledTimes(1)

    finishFirst(saved(7, 4))
    await vi.runAllTimersAsync()

    expect(update.mock.calls.map((call) => call[1])).toEqual([3, 4])
    expect(update.mock.calls[1][2].messages).toHaveLength(2)
  })

  test('does not create an empty conversation', async () => {
    const { saver, create } = setup()

    saver.schedule([])
    await vi.runAllTimersAsync()

    expect(create).not.toHaveBeenCalled()
  })

  test('after another tab saved first, stops saving until this copy is kept as a new conversation', async () => {
    const { saver, create, update, issues } = setup(7, 3)
    update.mockRejectedValue(serverError(409, 'PLAYGROUND_CONVERSATION_STALE'))
    create.mockResolvedValue(saved(8, 1))

    saver.schedule(messages('mine'))
    await vi.runAllTimersAsync()
    saver.schedule(messages('mine', 'more'))
    await vi.runAllTimersAsync()

    expect(update).toHaveBeenCalledTimes(1)
    expect(issues).toHaveLength(1)
    expect(issues[0]?.kind).toBe('stale')
    expect(getServerErrorMessage(issues[0]?.error)).toBe(
      'PLAYGROUND_CONVERSATION_STALE text'
    )

    await saver.saveAsNew()

    expect(create).toHaveBeenCalledTimes(1)
    expect(create.mock.calls[0][0].messages).toHaveLength(2)
    expect(issues.at(-1)).toBeNull()
  })

  test('a deleted conversation also waits to be kept as a new one', async () => {
    const { saver, update, issues } = setup(7, 3)
    update.mockRejectedValue(
      serverError(404, 'PLAYGROUND_CONVERSATION_NOT_FOUND')
    )

    saver.schedule(messages('mine'))
    await vi.runAllTimersAsync()
    await saver.retry()

    expect(issues[0]?.kind).toBe('missing')
    expect(update).toHaveBeenCalledTimes(1)
  })

  test('after a full save, keeps the messages and tries again on the next change or on retry', async () => {
    const { saver, update, issues } = setup(7, 3)
    update
      .mockRejectedValueOnce(
        serverError(409, 'PLAYGROUND_CONVERSATION_STORAGE_FULL')
      )
      .mockRejectedValueOnce(
        serverError(500, 'PLAYGROUND_CONVERSATION_STORAGE_FAILED')
      )
      .mockResolvedValueOnce(saved(7, 4))

    saver.schedule(messages('a'))
    await vi.runAllTimersAsync()
    await saver.flush()
    expect(update).toHaveBeenCalledTimes(1)
    expect(issues.at(-1)?.kind).toBe('full')

    saver.schedule(messages('a', 'b'))
    await vi.runAllTimersAsync()
    expect(update).toHaveBeenCalledTimes(2)
    expect(issues.at(-1)?.kind).toBe('failed')

    await saver.retry()
    expect(update).toHaveBeenCalledTimes(3)
    expect(update.mock.calls[2][2].messages).toHaveLength(2)
    expect(issues.at(-1)).toBeNull()
  })

  test('a change made while a save fails is still sent', async () => {
    const { saver, update, issues } = setup(7, 3)
    let failFirst: (error: unknown) => void = () => undefined
    update
      .mockImplementationOnce(
        () => new Promise((_resolve, reject) => (failFirst = reject))
      )
      .mockResolvedValueOnce(saved(7, 4))

    saver.schedule(messages('a'))
    await vi.advanceTimersByTimeAsync(DELAY)
    saver.schedule(messages('a', 'b'))
    await vi.advanceTimersByTimeAsync(DELAY)
    expect(update).toHaveBeenCalledTimes(1)
    failFirst(new Error('Network Error'))
    await vi.runAllTimersAsync()

    expect(update).toHaveBeenCalledTimes(2)
    expect(update.mock.calls[1][2].messages).toHaveLength(2)
    expect(issues.map((issue) => issue?.kind ?? null)).toEqual(['failed', null])
  })

  test('dispose sends a waiting change at once; discard drops it', async () => {
    const kept = setup(7, 1)
    kept.update.mockResolvedValue(saved(7, 2))
    kept.saver.schedule(messages('a'))
    kept.saver.dispose()
    await vi.advanceTimersByTimeAsync(0)
    expect(kept.update).toHaveBeenCalledTimes(1)
    kept.saver.schedule(messages('a', 'b'))
    await vi.runAllTimersAsync()
    expect(kept.update).toHaveBeenCalledTimes(1)

    const dropped = setup(7, 1)
    dropped.saver.schedule(messages('a'))
    dropped.saver.discard()
    await vi.runAllTimersAsync()
    expect(dropped.update).not.toHaveBeenCalled()
  })

  test('after discard, a save already sent reports nothing', async () => {
    const { saver, update, onSaved, issues } = setup(7, 1)
    let answer: (conversation: SavedConversation) => void = () => {}
    update.mockImplementation(
      () =>
        new Promise((resolve) => {
          answer = resolve
        })
    )

    saver.schedule(messages('a'))
    await vi.advanceTimersByTimeAsync(DELAY)
    expect(update).toHaveBeenCalledTimes(1)
    saver.discard()
    answer(saved(7, 2))
    await vi.runAllTimersAsync()

    // A deleted conversation is not listed again by its last save.
    expect(onSaved).not.toHaveBeenCalled()
    expect(issues).toEqual([])
  })

  test('tells whether changes are still unsaved', async () => {
    const { saver, update } = setup(7, 1)
    update.mockRejectedValueOnce(
      serverError(409, 'PLAYGROUND_CONVERSATION_STALE')
    )
    expect(saver.hasUnsavedChanges()).toBe(false)

    saver.schedule(messages('a'))
    expect(saver.hasUnsavedChanges()).toBe(true)
    await saver.flush()
    // Refused: the changes wait for the user's decision.
    expect(saver.hasUnsavedChanges()).toBe(true)

    const { saver: fresh, update: freshUpdate } = setup(8, 0)
    freshUpdate.mockResolvedValue(saved(8, 1))
    fresh.schedule(messages('b'))
    await fresh.flush()
    expect(fresh.hasUnsavedChanges()).toBe(false)
  })
})
