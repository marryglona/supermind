import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { expect, it, vi } from 'vitest'

import { PaymentMethodsVisualEditor } from '../payment-methods-visual-editor'

it('starts without templates and allows entering a custom payment method', async () => {
  render(<PaymentMethodsVisualEditor value='[]' onChange={vi.fn()} />)
  expect(screen.queryByRole('button', { name: 'Templates' })).not.toBeInTheDocument()
  await userEvent.click(screen.getByRole('button', { name: 'Add method' }))
  expect(screen.getByLabelText('Name')).toHaveValue('')
  await userEvent.type(screen.getByLabelText('Name'), 'My payment')
  expect(screen.getByLabelText('Name')).toHaveValue('My payment')
})
