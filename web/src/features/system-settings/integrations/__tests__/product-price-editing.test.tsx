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
import { expect, test, vi } from 'vitest'

import { CreemProductDialog } from '../creem-product-dialog'

test('a cleared product price cannot save the old price and can be replaced with a fraction', async () => {
  const user = userEvent.setup()
  const onSave = vi.fn()
  const product = {
    name: 'Basic',
    productId: 'prod_basic',
    price: 9,
    quota: 5000,
    currency: 'USD' as const,
  }
  render(
    <CreemProductDialog
      open
      onOpenChange={vi.fn()}
      onSave={onSave}
      editData={product}
    />
  )
  const price = screen.getByRole('spinbutton', { name: 'Price' })
  await user.click(price)
  await user.clear(price)
  expect(price).toHaveValue(null)
  await user.click(screen.getByRole('button', { name: 'Update' }))
  expect(onSave).not.toHaveBeenCalled()
  await user.type(price, '0.25')
  await user.click(screen.getByRole('button', { name: 'Update' }))
  expect(onSave).toHaveBeenCalledWith({ ...product, price: 0.25 })
})
