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
import * as React from 'react'
import userEvent from '@testing-library/user-event'
import { expect, test } from 'vitest'

import { PasswordInput } from '../password-input'

test('the visibility toggle names the action it will take and unmasks the value', async () => {
  const user = userEvent.setup()
  render(<PasswordInput aria-label='Password' defaultValue='secret-value' />)
  const input = screen.getByLabelText('Password')
  expect(input).toHaveAttribute('type', 'password')

  await user.click(screen.getByRole('button', { name: 'Show password' }))

  expect(input).toHaveAttribute('type', 'text')
  expect(
    screen.getByRole('button', { name: 'Hide password' })
  ).toBeInTheDocument()
})

test('the toggle is vertically centered by layout, so the press animation cannot move it away from the pointer', () => {
  render(<PasswordInput aria-label='Password' defaultValue='secret-value' />)

  const toggle = screen.getByRole('button', { name: 'Show password' })
  expect(toggle).toHaveClass('my-auto')
  expect(toggle).not.toHaveClass('-translate-y-1/2')
})

test('a shared visibility state reveals and hides every password field on the form', async () => {
  const user = userEvent.setup()
  function TwoFieldForm() {
    const [visible, setVisible] = React.useState(false)
    return (
      <>
        <PasswordInput
          aria-label='Password'
          defaultValue='secret-value'
          visible={visible}
          onVisibleChange={setVisible}
        />
        <PasswordInput
          aria-label='Confirm password'
          defaultValue='secret-value'
          visible={visible}
          onVisibleChange={setVisible}
        />
      </>
    )
  }
  render(<TwoFieldForm />)
  const password = screen.getByLabelText('Password')
  const confirmation = screen.getByLabelText('Confirm password')

  await user.click(screen.getAllByRole('button', { name: 'Show password' })[0])
  expect(password).toHaveAttribute('type', 'text')
  expect(confirmation).toHaveAttribute('type', 'text')

  await user.click(screen.getAllByRole('button', { name: 'Hide password' })[1])
  expect(password).toHaveAttribute('type', 'password')
  expect(confirmation).toHaveAttribute('type', 'password')
})
