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
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import {
  createMemoryHistory,
  createRootRoute,
  createRouter,
  RouterProvider,
} from '@tanstack/react-router'
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { expect, it, vi } from 'vitest'

import { api } from '@/lib/api'

import { SetupWizard } from '../setup-wizard'

it('moves the current-step announcement to the administrator step after Next', async () => {
  vi.spyOn(api, 'get').mockResolvedValue({
    data: {
      success: true,
      data: { status: false, root_init: false, database_type: 'sqlite' },
    },
  })
  const client = new QueryClient()
  const router = createRouter({
    routeTree: createRootRoute({ component: SetupWizard }),
    history: createMemoryHistory({ initialEntries: ['/'] }),
  })
  const user = userEvent.setup()
  render(
    <QueryClientProvider client={client}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  )
  const next = await screen.findByRole('button', { name: 'Next' })
  expect(screen.getByRole('listitem', { current: 'step' })).toHaveTextContent(
    'Database check'
  )
  await user.click(next)
  expect(screen.getByRole('listitem', { current: 'step' })).toHaveTextContent(
    'Administrator account'
  )
  const username = screen.getByRole('textbox', {
    name: 'Administrator username',
  })
  await user.type(username, 'я'.repeat(12))
  expect(username).not.toBeInvalid()
  await user.keyboard('я')
  expect(username).toHaveAccessibleDescription(
    'Username must be 12 characters or fewer'
  )
  await user.type(screen.getByLabelText('Password'), 'Forest7!Lake')
  await user.type(screen.getByLabelText('Confirm password'), 'Forest7!Lake')
  await user.click(next)
  expect(username).toBeInvalid()
  await user.click(username)
  await user.keyboard('{End}{Backspace}')
  expect(username).not.toBeInvalid()
  await user.click(next)
  expect(screen.getByRole('listitem', { current: 'step' })).toHaveTextContent(
    'Review & initialize'
  )
})

it('rules the steps off with a hairline and marks only the current one with the brand rule', async () => {
  vi.spyOn(api, 'get').mockResolvedValue({
    data: {
      success: true,
      data: { status: false, root_init: false, database_type: 'sqlite' },
    },
  })
  const router = createRouter({
    routeTree: createRootRoute({ component: SetupWizard }),
    history: createMemoryHistory({ initialEntries: ['/'] }),
  })
  render(
    <QueryClientProvider client={new QueryClient()}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  )
  await screen.findByRole('button', { name: 'Next' })
  const steps = screen.getAllByRole('listitem')
  expect(steps).toHaveLength(3)
  expect(steps[0]).toHaveAttribute('aria-current', 'step')
  expect(steps[0]).toHaveClass('border-t-2', 'border-brand')
  for (const step of steps.slice(1)) {
    expect(step).toHaveClass('border-t-2')
    expect(step).not.toHaveClass('border-brand')
  }
})
