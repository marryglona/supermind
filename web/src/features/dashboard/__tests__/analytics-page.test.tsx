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
  createRoute,
  createRouter,
  RouterProvider,
} from '@tanstack/react-router'
import { cleanup, render, screen, within } from '@testing-library/react'
import { afterEach, expect, test, vi } from 'vitest'

import { api } from '@/lib/api'
import { ROLE } from '@/lib/roles'
import { useAuthStore } from '@/stores/auth-store'

import { Dashboard } from '../index'

vi.mock('@visactor/react-vchart', () => ({ VChart: () => <canvas /> }))
vi.mock('@visactor/vchart', () => ({
  ThemeManager: { registerTheme: vi.fn(), setCurrentTheme: vi.fn() },
}))

let queryClient: QueryClient | undefined

async function renderAnalytics(path: string, role: number) {
  useAuthStore.getState().auth.setUser({ id: 1, username: 'alice', role })
  // The charts read their data; an empty answer is enough for the page frame.
  vi.spyOn(api, 'get').mockResolvedValue({ data: { success: true, data: [] } })
  const root = createRootRoute()
  const auth = createRoute({ getParentRoute: () => root, id: '_authenticated' })
  const dashboard = createRoute({
    getParentRoute: () => auth,
    path: '/dashboard/$section',
    component: Dashboard,
  })
  const router = createRouter({
    routeTree: root.addChildren([auth.addChildren([dashboard])]),
    history: createMemoryHistory({ initialEntries: [path] }),
  })
  queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  await router.load()
  render(
    <QueryClientProvider client={queryClient}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  )
}

afterEach(async () => {
  cleanup()
  await queryClient?.cancelQueries()
  queryClient?.clear()
  vi.restoreAllMocks()
  useAuthStore.getState().auth.setUser(null)
})

test('the analytics page is named like its sidebar entry and tabs its views', async () => {
  await renderAnalytics('/dashboard/flow', ROLE.USER)

  expect(
    await screen.findByRole('heading', { name: 'Analytics', level: 1 })
  ).toBeVisible()
  const tabs = screen.getByRole('tablist', { name: 'Analytics' })
  expect(
    within(tabs)
      .getAllByRole('tab')
      .map((tab) => tab.textContent)
  ).toEqual(['Models', 'Flow'])
  expect(within(tabs).getByRole('tab', { name: 'Flow' })).toHaveAttribute(
    'aria-selected',
    'true'
  )
})

test('an administrator also gets the users view', async () => {
  await renderAnalytics('/dashboard/models', ROLE.ADMIN)

  const tabs = await screen.findByRole('tablist', { name: 'Analytics' })
  expect(
    within(tabs)
      .getAllByRole('tab')
      .map((tab) => tab.textContent)
  ).toEqual(['Models', 'Flow', 'Users'])
})
