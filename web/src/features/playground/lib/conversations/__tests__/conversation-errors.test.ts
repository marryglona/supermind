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
import { describe, expect, test } from 'vitest'

import { getSaveIssue } from '../conversation-errors'

const HTTP_CONFLICT = 409
const HTTP_SERVER_ERROR = 500

// As axios rejects a request the server refused: the error carries axios's
// own code, and the server's code sits in the response body.
function refused(status: number, code: string, message: string) {
  return new AxiosError(
    `Request failed with status code ${status}`,
    'ERR_BAD_REQUEST',
    undefined,
    undefined,
    {
      status,
      data: { success: false, message, code },
    } as AxiosResponse
  )
}

describe('getSaveIssue', () => {
  test.each([
    ['PLAYGROUND_CONVERSATION_STALE', 'stale'],
    ['PLAYGROUND_CONVERSATION_NOT_FOUND', 'missing'],
    ['PLAYGROUND_CONVERSATION_LIMIT', 'full'],
    ['PLAYGROUND_CONVERSATION_STORAGE_FULL', 'full'],
    ['PLAYGROUND_CONVERSATION_TOO_LARGE', 'full'],
  ])('reads %s from the response body', (code, kind) => {
    const error = refused(HTTP_CONFLICT, code, 'Server says why')
    expect(getSaveIssue(error)).toEqual({ kind, error })
  })

  test('treats other refusals and network errors as failed', () => {
    expect(
      getSaveIssue(refused(HTTP_SERVER_ERROR, 'SOMETHING_ELSE', 'Broken')).kind
    ).toBe('failed')
    expect(
      getSaveIssue(new AxiosError('Network Error', 'ERR_NETWORK')).kind
    ).toBe('failed')
    // A code that names an object property is not a known issue.
    expect(
      getSaveIssue(refused(HTTP_CONFLICT, 'constructor', 'Odd')).kind
    ).toBe('failed')
  })
})
