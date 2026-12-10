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
import { getServerErrorSources } from '@/lib/server-error-message'

/**
 * Why a conversation is not saved:
 * - stale: another tab saved it first; reload it or keep this copy apart.
 * - missing: it was deleted elsewhere; only a new copy can keep it.
 * - full: a limit of the server; saving resumes once there is room.
 * - failed: any other failure, such as the network.
 */
export type SaveIssueKind = 'stale' | 'missing' | 'full' | 'failed'

export interface SaveIssue {
  kind: SaveIssueKind
  /** What the save failed with; read its message when shown, in the current language. */
  error: unknown
}

const ISSUE_KINDS = new Map<string, SaveIssueKind>([
  ['PLAYGROUND_CONVERSATION_STALE', 'stale'],
  ['PLAYGROUND_CONVERSATION_NOT_FOUND', 'missing'],
  ['PLAYGROUND_CONVERSATION_LIMIT', 'full'],
  ['PLAYGROUND_CONVERSATION_STORAGE_FULL', 'full'],
  ['PLAYGROUND_CONVERSATION_TOO_LARGE', 'full'],
])

export function getSaveIssue(error: unknown): SaveIssue {
  // An axios error carries axios's own code, such as ERR_BAD_REQUEST, ahead
  // of the server's code in the response body, so look for a code this knows.
  for (const source of getServerErrorSources(error)) {
    const kind =
      typeof source.code === 'string' ? ISSUE_KINDS.get(source.code) : undefined
    if (kind) return { kind, error }
  }
  return { kind: 'failed', error }
}
