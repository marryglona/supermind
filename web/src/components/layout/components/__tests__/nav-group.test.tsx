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
import {
  createMemoryHistory,
  createRootRoute,
  createRouter,
  RouterProvider,
} from '@tanstack/react-router'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { expect, test } from 'vitest'

import { SidebarProvider } from '@/components/ui/sidebar'

import { NavGroup } from '../nav-group'

function indicators() {
  return document.querySelectorAll('[data-slot="nav-active-indicator"]')
}

function entryOf(name: string) {
  return screen.getByRole('link', { name }).closest('li') as HTMLElement
}

async function renderNavigationAt(path: string) {
  const router = createRouter({
    routeTree: createRootRoute({
      component: () => (
        <SidebarProvider>
          <NavGroup
            title='General'
            items={[
              { title: 'Overview', url: '/dashboard/overview' },
              { title: 'Usage Logs', url: '/usage-logs' },
            ]}
          />
        </SidebarProvider>
      ),
    }),
    history: createMemoryHistory({ initialEntries: [path] }),
  })
  await router.load()
  render(<RouterProvider router={router} />)
  await screen.findByRole('link', { name: 'Overview' })
}

test('marks the current page with the single active indicator', async () => {
  await renderNavigationAt('/dashboard/overview')

  expect(screen.getByRole('link', { name: 'Overview' })).toHaveAttribute(
    'data-active'
  )
  expect(indicators()).toHaveLength(1)
  expect(entryOf('Overview')).toContainElement(indicators()[0] as HTMLElement)
})

test('moves the active indicator to the page the user opens', async () => {
  await renderNavigationAt('/dashboard/overview')

  await userEvent.click(screen.getByRole('link', { name: 'Usage Logs' }))

  await waitFor(() => {
    expect(screen.getByRole('link', { name: 'Usage Logs' })).toHaveAttribute(
      'data-active'
    )
  })
  expect(indicators()).toHaveLength(1)
  expect(entryOf('Usage Logs')).toContainElement(indicators()[0] as HTMLElement)
  expect(screen.getByRole('link', { name: 'Overview' })).not.toHaveAttribute(
    'data-active'
  )
})

test('shows no indicator when the page is not in the group', async () => {
  await renderNavigationAt('/wallet')

  expect(indicators()).toHaveLength(0)
})

test('labels the group with its name alone', async () => {
  await renderNavigationAt('/dashboard/overview')

  expect(screen.getByText('General')).toHaveTextContent(/^General$/)
})
