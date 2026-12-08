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
import type { LogCategory } from '../types'

/**
 * Row ids that name each log on a page (newest first) across refreshes.
 *
 * Task and drawing logs keep their database id. A usage log's `id` cannot
 * serve: for users, and on a ClickHouse log database, the server numbers
 * logs by their place in the list. Usage logs are told apart by time, type
 * and request id instead. Repeats get a counter from the oldest end, so the
 * ids of logs already listed stay the same when newer logs arrive on top.
 */
export function getLogRowIds(
  logCategory: LogCategory,
  logs: readonly Record<string, unknown>[]
): string[] {
  const ids: string[] = Array.from({ length: logs.length })
  const repeats = new Map<string, number>()
  for (let index = logs.length - 1; index >= 0; index -= 1) {
    const log = logs[index]
    const identity =
      logCategory === 'common'
        ? `${log.created_at}:${log.type}:${log.request_id ?? ''}`
        : String(log.id)
    const repeat = repeats.get(identity) ?? 0
    repeats.set(identity, repeat + 1)
    ids[index] = repeat === 0 ? identity : `${identity}#${repeat}`
  }
  return ids
}
