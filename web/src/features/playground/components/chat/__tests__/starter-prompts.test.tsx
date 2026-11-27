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
import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { expect, it, vi } from 'vitest'

import { PlaygroundEmptyState } from '../playground-empty-state'

it('offers keyboard-selectable prompts in the named new-chat region', async () => {
  const user = userEvent.setup()
  const select = vi.fn()
  render(<PlaygroundEmptyState onSelectPrompt={select} />)
  const prompts = within(
    screen.getByRole('region', { name: 'Start a new chat' })
  )
  await user.tab()
  expect(prompts.getByRole('button', { name: 'Analyze data' })).toHaveFocus()
  await user.keyboard('{Enter}')
  expect(select).toHaveBeenCalledWith('Analyze data')
})
