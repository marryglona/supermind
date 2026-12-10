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
import { describe, expect, test } from 'vitest'

import type { Message, SavedConversation } from '../../../types'
import {
  filterConversations,
  getConversationTitle,
  groupConversations,
  upsertConversation,
} from '../saved-conversation-utils'

function userMessage(content: string): Message {
  return { key: content, from: 'user', versions: [{ id: 'v', content }] }
}

function conversation(
  id: number,
  title: string,
  updatedAt: number
): SavedConversation {
  return { id, title, revision: 1, created_at: 1, updated_at: updatedAt }
}

describe('getConversationTitle', () => {
  test('takes the first non-empty line of the first user message', () => {
    const messages: Message[] = [
      { key: 's', from: 'system', versions: [{ id: 'v', content: 'Rules' }] },
      userMessage('\n  Compare   two\tmodels  \nsecond line'),
      userMessage('Later question'),
    ]

    expect(getConversationTitle(messages)).toBe('Compare two models')
  })

  test('cuts a long first line at 80 characters without splitting one', () => {
    const title = getConversationTitle([userMessage('😀'.repeat(100))])

    expect([...title]).toHaveLength(80)
    expect(title).toBe('😀'.repeat(80))
  })

  test('is empty when no user message has text yet', () => {
    expect(getConversationTitle([])).toBe('')
    expect(getConversationTitle([userMessage('   ')])).toBe('')
  })
})

describe('upsertConversation', () => {
  test('moves a saved conversation to the top with its new title', () => {
    const list = [conversation(2, 'B', 200), conversation(1, 'A', 100)]

    const next = upsertConversation(list, conversation(1, 'A2', 300))

    expect(next.map((item) => [item.id, item.title])).toEqual([
      [1, 'A2'],
      [2, 'B'],
    ])
  })

  test('adds a new conversation and keeps only the list fields', () => {
    const saved = { ...conversation(3, 'C', 150), messages: [] }

    const next = upsertConversation([conversation(2, 'B', 200)], saved)

    expect(next.map((item) => item.id)).toEqual([2, 3])
    expect(next[1]).not.toHaveProperty('messages')
  })

  test('keeps a newer revision the list already has', () => {
    // Another tab's save, fetched with the list, outranks this tab's older one.
    const newer = { ...conversation(1, 'From the other tab', 300), revision: 3 }
    const older = { ...conversation(1, 'From this tab', 200), revision: 2 }

    expect(upsertConversation([newer], older)).toEqual([newer])
  })
})

describe('groupConversations', () => {
  test('groups by the local day of the last save and drops empty groups', () => {
    const now = new Date(2026, 11, 10, 9, 30)
    const at = (day: number, hour: number) =>
      new Date(2026, 11, day, hour).getTime() / 1000

    const groups = groupConversations(
      [
        conversation(1, 'this morning', at(10, 0)),
        conversation(2, 'last night', at(9, 23)),
        conversation(3, 'two days ago', at(8, 12)),
      ],
      now
    )

    expect(groups.map((group) => group.key)).toEqual([
      'today',
      'yesterday',
      'earlier',
    ])
    expect(groups.map((group) => group.conversations[0].id)).toEqual([1, 2, 3])
    expect(
      groupConversations([conversation(1, 'x', at(10, 1))], now)
    ).toHaveLength(1)
  })
})

describe('filterConversations', () => {
  test('matches the title regardless of case, and returns all for a blank query', () => {
    const list = [conversation(1, 'Retry policy', 2), conversation(2, 'SQL', 1)]

    expect(filterConversations(list, '  retry ')).toEqual([list[0]])
    expect(filterConversations(list, 'ПОИСК')).toEqual([])
    expect(filterConversations(list, ' ')).toBe(list)
  })
})
