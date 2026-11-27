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
import { expect, test } from 'vitest'

import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '../select'

test('long model IDs wrap in open options without widening the closed trigger', () => {
  const model = 'organization/production-model-with-a-long-version-identifier'
  render(
    <Select defaultValue={model} defaultOpen>
      <SelectTrigger aria-label='Model'>
        <SelectValue />
      </SelectTrigger>
      <SelectContent>
        <SelectItem value={model}>{model}</SelectItem>
      </SelectContent>
    </Select>
  )
  expect(
    screen.getByText(model, { selector: '[data-slot="select-item-text"]' })
  ).toHaveClass('wrap-anywhere')
  expect(
    screen.getByRole('combobox', { name: 'Model', hidden: true })
  ).toHaveClass('max-w-full')
})
