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
import { cleanup, render, screen } from '@testing-library/react'
import { afterEach, expect, test, vi } from 'vitest'

import { api } from '@/lib/api'
import { ROLE } from '@/lib/roles'
import { useAuthStore } from '@/stores/auth-store'

import { Pricing } from '..'

// The page's details sheet draws charts; the catalog states draw none.
vi.mock('@/lib/vchart', () => ({
  VChart: () => null,
  ThemeManager: { registerTheme: vi.fn(), setCurrentTheme: vi.fn() },
}))

afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
  useAuthStore.getState().auth.reset()
})

// The /api/pricing answer; `null` makes the request fail.
function renderCatalog(options: {
  role: number
  pricing: { data: unknown[]; vendors: unknown[] } | null
}) {
  useAuthStore.setState((state) => ({
    auth: {
      ...state.auth,
      user: { id: 1, username: 'alice', role: options.role },
    },
  }))
  vi.spyOn(api, 'get').mockImplementation(async (url) => {
    if (url === '/api/pricing') {
      if (!options.pricing) throw new Error('network down')
      return {
        data: {
          success: true,
          group_ratio: { default: 1 },
          usable_group: { default: 'Default' },
          ...options.pricing,
        },
      }
    }
    return { data: { success: true, data: {} } }
  })

  const rootRoute = createRootRoute()
  const authenticated = createRoute({
    getParentRoute: () => rootRoute,
    id: '_authenticated',
  })
  const pricing = createRoute({
    getParentRoute: () => authenticated,
    path: '/pricing/',
    component: Pricing,
  })
  const channels = createRoute({
    getParentRoute: () => authenticated,
    path: '/channels',
  })
  const router = createRouter({
    routeTree: rootRoute.addChildren([
      authenticated.addChildren([pricing, channels]),
    ]),
    history: createMemoryHistory({ initialEntries: ['/pricing/'] }),
  })
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false, gcTime: 0 } },
  })
  render(
    <QueryClientProvider client={queryClient}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  )
}

test('an empty catalog tells a client that no model is available yet and offers nothing to filter', async () => {
  renderCatalog({ role: ROLE.USER, pricing: { data: [], vendors: [] } })

  expect(await screen.findByText('No models available')).toBeVisible()
  expect(
    screen.getByText(
      'No models are available to your account yet. Ask your administrator to add one.'
    )
  ).toBeVisible()
  expect(screen.queryByText('No models match your current filters.')).toBeNull()
  expect(screen.queryByRole('textbox', { name: 'Search models' })).toBeNull()
  expect(screen.queryByRole('complementary')).toBeNull()
  expect(screen.queryByRole('button', { name: 'Filter' })).toBeNull()
  expect(screen.queryByRole('link', { name: 'Open Channels' })).toBeNull()
})

test('an empty catalog sends an admin to the Channels page', async () => {
  renderCatalog({ role: ROLE.ADMIN, pricing: { data: [], vendors: [] } })

  expect(
    await screen.findByText(
      'No enabled channel offers a model to your groups yet. Add a channel or enable one, and its models appear here.'
    )
  ).toBeVisible()
  expect(screen.getByRole('link', { name: 'Open Channels' })).toHaveAttribute(
    'href',
    '/channels'
  )
})

test('a catalog that failed to load offers a retry instead of calling itself empty', async () => {
  renderCatalog({ role: ROLE.USER, pricing: null })

  expect(await screen.findByText('Failed to load models')).toBeVisible()
  expect(screen.getByRole('button', { name: 'Retry' })).toBeVisible()
  expect(screen.queryByText('No models available')).toBeNull()
})

test('a catalog with models keeps its search and filters', async () => {
  renderCatalog({
    role: ROLE.USER,
    pricing: {
      data: [
        {
          id: 1,
          model_name: 'chat-model',
          enable_groups: ['default'],
          supported_endpoint_types: ['openai'],
        },
      ],
      vendors: [],
    },
  })

  expect(
    await screen.findByRole('textbox', { name: 'Search models' })
  ).toBeVisible()
  expect(screen.getByRole('button', { name: 'Endpoint Type' })).toBeVisible()
  expect(screen.queryByText('No models available')).toBeNull()
})
