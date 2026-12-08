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
import type { UseQueryResult } from '@tanstack/react-query'
import { useState } from 'react'

type FirstAnswer = Pick<UseQueryResult, 'isLoading' | 'failureCount'>

/**
 * Whether panels that are shaped by several reads may be shown.
 *
 * Shown as each read answers, such panels push each other around: a list
 * grows, a card appears above another. This turns true once every read has
 * answered once and then stays true, so the panels appear together and a
 * later refetch never hides them again. A read that failed once counts as
 * answered (its panel shows its fallback while it retries), and a disabled
 * read is never waited for.
 */
export function useFirstAnswers(reads: FirstAnswer[]): boolean {
  const pending = reads.some(
    (read) => read.isLoading && read.failureCount === 0
  )
  const [answered, setAnswered] = useState(!pending)
  // Set while rendering, so the frame that has the answers also shows them.
  if (!answered && !pending) setAnswered(true)
  return answered
}
