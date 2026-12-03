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
import { ERROR_MESSAGES } from '../../constants'
import type {
  ChatCompletionAnnotation,
  ChatCompletionChunk,
  MessageSource,
} from '../../types'

const STREAM_DONE_MESSAGE = '[DONE]'
const STREAM_CLOSED_READY_STATE = 2

export type StreamUpdateType = 'reasoning' | 'content'

export type StreamMessageUpdate =
  | { type: StreamUpdateType; chunk: string }
  | { type: 'sources'; sources: MessageSource[] }
  | { type: 'error'; error: StreamErrorDetails }

type StreamErrorPayload = {
  error?: {
    code?: string | number | null
    message?: string
  }
}

export type StreamErrorDetails = {
  errorCode?: string
  errorMessage: string
}

export function parseStreamErrorDetails(data?: string): StreamErrorDetails {
  const fallbackMessage = data || ERROR_MESSAGES.API_REQUEST_ERROR

  if (!data) {
    return { errorMessage: fallbackMessage }
  }

  try {
    const parsed = JSON.parse(data) as StreamErrorPayload

    if (!parsed?.error) {
      return { errorMessage: fallbackMessage }
    }

    return {
      errorCode: parsed.error.code ? String(parsed.error.code) : undefined,
      errorMessage: parsed.error.message || fallbackMessage,
    }
  } catch {
    return { errorMessage: fallbackMessage }
  }
}

// Upstream URLs end up in links, so only http(s) citations are kept.
export function parseAnnotationSources(
  annotations?: ChatCompletionAnnotation[] | null
): MessageSource[] {
  const sources: MessageSource[] = []
  for (const annotation of annotations ?? []) {
    const href = annotation.url_citation?.url?.trim()
    if (annotation.type !== 'url_citation' || !href) continue
    if (!/^https?:\/\//i.test(href)) continue
    if (sources.some((source) => source.href === href)) continue
    sources.push({
      href,
      title: annotation.url_citation?.title?.trim() || href,
    })
  }
  return sources
}

export function parseStreamMessageUpdates(data: string): StreamMessageUpdate[] {
  const chunk = JSON.parse(data) as ChatCompletionChunk & StreamErrorPayload
  // The relay reports failures after headers are sent as an in-band error chunk.
  if (chunk.error) {
    return [{ type: 'error', error: parseStreamErrorDetails(data) }]
  }

  const delta = chunk.choices?.[0]?.delta

  if (!delta) {
    return []
  }

  const updates: StreamMessageUpdate[] = []
  const reasoning = delta.reasoning_content ?? delta.reasoning

  if (reasoning) {
    updates.push({ type: 'reasoning', chunk: reasoning })
  }

  if (delta.content) {
    updates.push({ type: 'content', chunk: delta.content })
  }

  const sources = parseAnnotationSources(delta.annotations)
  if (sources.length > 0) {
    updates.push({ type: 'sources', sources })
  }

  return updates
}

export function isStreamDoneMessage(data: string): boolean {
  return data === STREAM_DONE_MESSAGE
}

export function isStreamClosedReadyState(readyState?: number): boolean {
  return readyState === STREAM_CLOSED_READY_STATE
}
