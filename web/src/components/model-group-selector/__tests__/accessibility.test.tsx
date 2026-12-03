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

import { ModelGroupSelector } from '../../model-group-selector'

// A combobox takes its accessible name from a label, not from its content.
it('names the model and group combobox for screen readers while it is disabled', () => {
  render(
    <ModelGroupSelector
      selectedModel=''
      models={[]}
      onModelChange={() => undefined}
      selectedGroup=''
      groups={[]}
      onGroupChange={() => undefined}
      disabled
    />
  )

  expect(screen.getByRole('combobox', { name: 'Select model' })).toBeDisabled()
})

it('starts with an empty model search each time the selector reopens', async () => {
  const user = userEvent.setup()
  render(
    <ModelGroupSelector
      selectedModel='gpt-4o'
      models={[
        { label: 'gpt-4o', value: 'gpt-4o' },
        { label: 'claude', value: 'claude' },
      ]}
      onModelChange={() => undefined}
      selectedGroup='default'
      groups={[{ label: 'default', value: 'default' }]}
      onGroupChange={() => undefined}
    />
  )

  const trigger = screen.getByRole('combobox', { name: 'Select model' })
  await user.click(trigger)
  await user.type(screen.getByPlaceholderText('Search models...'), 'claude')
  await user.keyboard('{Escape}')
  await user.click(trigger)

  expect(screen.getByPlaceholderText('Search models...')).toHaveValue('')
  expect(screen.getAllByRole('option')).toHaveLength(2)
})
