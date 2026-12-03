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
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { expect, it } from 'vitest'

import type { Message } from '../../../types'
import { PlaygroundChat } from '../playground-chat'

it('reveals hidden older messages on demand', async () => {
  const user = userEvent.setup()
  const messages: Message[] = Array.from({ length: 30 }, (_, index) => ({
    key: `m${index}`,
    from: index % 2 === 0 ? 'user' : 'assistant',
    versions: [{ id: `v${index}`, content: `message ${index}` }],
    status: 'complete',
  }))
  render(<PlaygroundChat messages={messages} />)

  expect(screen.queryByText('message 0')).not.toBeInTheDocument()
  await user.click(
    screen.getByRole('button', { name: 'Show earlier messages (6)' })
  )
  expect(screen.getByText('message 0')).toBeInTheDocument()
  expect(
    screen.queryByRole('button', { name: /Show earlier messages/ })
  ).not.toBeInTheDocument()
})
