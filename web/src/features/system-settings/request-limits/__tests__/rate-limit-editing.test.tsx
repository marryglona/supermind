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

import { RateLimitDialog } from '../rate-limit-dialog'

test('clearing a positive limit allows replacement and zero remains invalid', async () => {
  const user = userEvent.setup()
  const onSave = vi.fn()
  render(
    <RateLimitDialog
      open
      onOpenChange={vi.fn()}
      onSave={onSave}
      editData={{ groupName: 'basic', maxRequests: 0, maxSuccess: 1 }}
    />
  )
  const [, success] = screen.getAllByRole('spinbutton')
  await user.click(success)
  await user.clear(success)
  expect(success).toHaveValue(null)
  await user.type(success, '0')
  await user.click(screen.getByRole('button', { name: 'Update' }))
  expect(onSave).not.toHaveBeenCalled()
  await user.clear(success)
  await user.type(success, '15')
  await user.click(screen.getByRole('button', { name: 'Update' }))
  expect(onSave).toHaveBeenCalledWith({
    groupName: 'basic',
    maxRequests: 0,
    maxSuccess: 15,
  })
})
