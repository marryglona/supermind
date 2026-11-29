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
import { expect, it, vi } from 'vitest'

import { PaymentMethodsVisualEditor } from '../payment-methods-visual-editor'

it('starts without templates and allows entering a custom payment method', async () => {
  render(<PaymentMethodsVisualEditor value='[]' onChange={vi.fn()} />)
  expect(
    screen.queryByRole('button', { name: 'Templates' })
  ).not.toBeInTheDocument()
  await userEvent.click(screen.getByRole('button', { name: 'Add method' }))
  expect(screen.getByLabelText('Name')).toHaveValue('')
  await userEvent.type(screen.getByLabelText('Name'), 'My payment')
  expect(screen.getByLabelText('Name')).toHaveValue('My payment')
})
