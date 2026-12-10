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
import { act, renderHook } from '@testing-library/react'
import { afterEach, beforeEach, expect, test, vi } from 'vitest'

import { DEFAULT_CONFIG, DEFAULT_PARAMETER_ENABLED } from '../../constants'
import { appendUserMessagePair } from '../../lib'
import type { Message, MessageUsage } from '../../types'
import { useChatHandler } from '../use-chat-handler'

type StreamCallbacks = {
  onUpdate: (type: 'reasoning' | 'content', chunk: string) => void
  onUsage?: (usage: MessageUsage) => void
  onRequestId?: (requestId: string) => void
  onComplete: () => void
  onError: (error: string) => void
}

const stream = vi.hoisted(() => ({
  callbacks: null as StreamCallbacks | null,
}))
const api = vi.hoisted(() => ({
  getRequestQuota: vi.fn<(requestId: string) => Promise<number | undefined>>(),
}))

vi.mock('../use-stream-request', () => ({
  useStreamRequest: () => ({
    sendStreamRequest: (_payload: unknown, callbacks: StreamCallbacks) => {
      stream.callbacks = callbacks
    },
    stopStream: () => undefined,
    isStreaming: false,
  }),
}))

vi.mock('../../api', () => ({
  getRequestQuota: api.getRequestQuota,
  sendChatCompletion: vi.fn(),
}))

beforeEach(() => {
  vi.useFakeTimers()
})

afterEach(() => {
  vi.useRealTimers()
  api.getRequestQuota.mockReset()
  stream.callbacks = null
})

function renderChat() {
  let messages: Message[] = appendUserMessagePair([], 'Hello')
  const { result } = renderHook(() =>
    useChatHandler({
      config: { ...DEFAULT_CONFIG, model: 'gpt-5-mini', stream: true },
      parameterEnabled: DEFAULT_PARAMETER_ENABLED,
      onMessageUpdate: (updater) => {
        messages = updater(messages)
      },
    })
  )
  act(() => result.current.sendChat(messages))
  const answerKey = messages.at(-1)?.key
  return {
    answer: () => messages.find((message) => message.key === answerKey),
    callbacks: () => stream.callbacks as StreamCallbacks,
  }
}

test('writes the model, the tokens and the charged amount into the answer', async () => {
  // The usage log is written just after the last chunk, so the first
  // lookup finds nothing and the retry finds it.
  api.getRequestQuota
    .mockResolvedValueOnce(undefined)
    .mockResolvedValueOnce(6390)
  const chat = renderChat()

  act(() => {
    chat.callbacks().onRequestId?.('req-1')
    chat.callbacks().onUpdate('content', 'Hi')
    chat.callbacks().onUsage?.({
      model: 'gpt-5-mini',
      promptTokens: 478,
      completionTokens: 160,
    })
    chat.callbacks().onComplete()
  })
  await act(async () => {
    await vi.runAllTimersAsync()
  })

  expect(api.getRequestQuota).toHaveBeenCalledTimes(2)
  expect(api.getRequestQuota).toHaveBeenCalledWith('req-1')
  expect(chat.answer()).toMatchObject({
    requestId: 'req-1',
    usage: { model: 'gpt-5-mini', promptTokens: 478, completionTokens: 160 },
    quota: 6390,
  })
})

test('stops looking up after three attempts and shows no amount', async () => {
  api.getRequestQuota.mockResolvedValue(undefined)
  const chat = renderChat()

  act(() => {
    chat.callbacks().onRequestId?.('req-2')
    chat.callbacks().onComplete()
  })
  await act(async () => {
    await vi.runAllTimersAsync()
  })

  expect(api.getRequestQuota).toHaveBeenCalledTimes(3)
  expect(chat.answer()?.quota).toBeUndefined()
})

test('does not look up an answer that failed', async () => {
  const chat = renderChat()

  act(() => {
    chat.callbacks().onRequestId?.('req-3')
    chat.callbacks().onError('Upstream error')
  })
  await act(async () => {
    await vi.runAllTimersAsync()
  })

  expect(api.getRequestQuota).not.toHaveBeenCalled()
})
