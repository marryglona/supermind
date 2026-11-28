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
import { expect, it } from 'vitest'

import {
  GroupSelector,
  ModelGroupSelector,
  ModelSelector,
} from '../../model-group-selector'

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

it('names the separate model and group comboboxes for screen readers', () => {
  render(
    <>
      <ModelSelector
        selectedModel=''
        models={[]}
        onModelChange={() => undefined}
      />
      <GroupSelector
        selectedGroup=''
        groups={[]}
        onGroupChange={() => undefined}
      />
    </>
  )

  expect(screen.getByRole('combobox', { name: 'Select model' })).toBeVisible()
  expect(screen.getByRole('combobox', { name: 'Select group' })).toBeVisible()
})
