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
import type { Message, SavedConversation } from '../../types'

// The server takes titles of up to 120 characters; a list row shows far less.
const MAX_TITLE_CHARACTERS = 80

/** The conversation's title: the first line of its first user message. */
export function getConversationTitle(messages: Message[]): string {
  const first = messages.find((message) => message.from === 'user')
  const text = first?.versions[0]?.content ?? ''
  const line = text.split('\n').find((part) => part.trim()) ?? ''
  const characters = [...line.replaceAll(/\s+/g, ' ').trim()]
  return characters.slice(0, MAX_TITLE_CHARACTERS).join('')
}

/**
 * The list with a saved conversation put in its place, newest first. A newer
 * revision already in the list, such as another tab's save, stays.
 */
export function upsertConversation(
  conversations: SavedConversation[],
  saved: SavedConversation
): SavedConversation[] {
  const listed = conversations.find((item) => item.id === saved.id)
  if (listed && listed.revision > saved.revision) return conversations
  const summary: SavedConversation = {
    id: saved.id,
    title: saved.title,
    revision: saved.revision,
    created_at: saved.created_at,
    updated_at: saved.updated_at,
  }
  return [
    summary,
    ...conversations.filter((item) => item.id !== saved.id),
  ].sort((a, b) => b.updated_at - a.updated_at || b.id - a.id)
}

export type ConversationGroupKey = 'today' | 'yesterday' | 'earlier'

export interface ConversationGroup {
  key: ConversationGroupKey
  conversations: SavedConversation[]
}

/**
 * Groups the list by the local calendar day of the last save: today,
 * yesterday and earlier. Empty groups are left out; the order is kept.
 */
export function groupConversations(
  conversations: SavedConversation[],
  now: Date
): ConversationGroup[] {
  const startOfToday = new Date(now)
  startOfToday.setHours(0, 0, 0, 0)
  const startOfYesterday = new Date(startOfToday)
  startOfYesterday.setDate(startOfYesterday.getDate() - 1)

  const groups: ConversationGroup[] = [
    { key: 'today', conversations: [] },
    { key: 'yesterday', conversations: [] },
    { key: 'earlier', conversations: [] },
  ]
  for (const conversation of conversations) {
    const savedAt = conversation.updated_at * 1000
    let index = 2
    if (savedAt >= startOfToday.getTime()) {
      index = 0
    } else if (savedAt >= startOfYesterday.getTime()) {
      index = 1
    }
    groups[index].conversations.push(conversation)
  }
  return groups.filter((group) => group.conversations.length > 0)
}

/** The conversations whose title holds the query, ignoring case. */
export function filterConversations(
  conversations: SavedConversation[],
  query: string
): SavedConversation[] {
  const needle = query.trim().toLocaleLowerCase()
  if (!needle) return conversations
  return conversations.filter((conversation) =>
    conversation.title.toLocaleLowerCase().includes(needle)
  )
}
