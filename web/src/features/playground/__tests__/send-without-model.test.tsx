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
import userEvent from '@testing-library/user-event'
import { SSE } from 'sse.js'
import { afterEach, beforeEach, expect, test, vi } from 'vitest'

import { api } from '@/lib/api'
import { ROLE } from '@/lib/roles'
import { useAuthStore } from '@/stores/auth-store'

import { Playground } from '..'

// The stream request boundary: a constructed source is a chat request sent.
vi.mock('sse.js', () => ({
  SSE: vi.fn(function () {
    return { addEventListener: vi.fn(), stream: vi.fn(), close: vi.fn() }
  }),
}))

beforeEach(() => {
  localStorage.clear()
})

afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
  vi.mocked(SSE).mockClear()
  useAuthStore.getState().auth.reset()
})

async function renderChat(options: {
  role: number
  models: string[]
  // Models of a second group the account can use; no second group if unset.
  otherGroupModels?: string[]
}) {
  // A fresh access token, so the chat request needs no refresh first.
  useAuthStore.setState((state) => ({
    auth: {
      ...state.auth,
      user: { id: 1, username: 'alice', role: options.role },
      accessToken: 'access-token',
      accessExpiresAt: Math.floor(Date.now() / 1000) + 600,
    },
  }))
  vi.spyOn(api, 'get').mockImplementation(async (url, config) => {
    const answer = () => {
      if (url === '/api/user/self/groups') {
        return options.otherGroupModels
          ? {
              default: { desc: 'Default', ratio: 1 },
              vip: { desc: 'VIP', ratio: 2 },
            }
          : { default: { desc: 'Default', ratio: 1 } }
      }
      if (url === '/api/user/models') {
        const { group } = (config as { params: { group: string } }).params
        if (group === 'vip') return options.otherGroupModels ?? []
        // No group: the models of every group the account can use.
        if (group === '') {
          return [...options.models, ...(options.otherGroupModels ?? [])]
        }
        return options.models
      }
      if (url === '/api/playground/conversations') return { items: [] }
      throw new Error(`unexpected read of ${url}`)
    }
    return { data: { success: true, data: answer() } }
  })
  const post = vi.spyOn(api, 'post')

  const root = createRootRoute()
  const chat = createRoute({
    getParentRoute: () => root,
    path: '/chat',
    component: Playground,
  })
  const channels = createRoute({
    getParentRoute: () => root,
    path: '/channels',
  })
  const router = createRouter({
    routeTree: root.addChildren([chat, channels]),
    history: createMemoryHistory({ initialEntries: ['/chat'] }),
  })
  await router.load()
  render(
    <QueryClientProvider
      client={
        new QueryClient({ defaultOptions: { queries: { retry: false } } })
      }
    >
      <RouterProvider router={router} />
    </QueryClientProvider>
  )
  return { post }
}

test('a client whose group has no model is told to ask an administrator, with no prompts to click', async () => {
  await renderChat({ role: ROLE.USER, models: [] })

  const emptyChat = within(
    await screen.findByRole('region', { name: 'Start a new chat' })
  )
  const notice = await emptyChat.findByRole('alert')
  expect(notice).toHaveTextContent('No models available')
  expect(notice).toHaveTextContent('Ask your administrator to add one.')
  expect(
    within(notice).queryByRole('link', { name: 'Open Channels' })
  ).not.toBeInTheDocument()
  expect(
    emptyChat.queryByRole('button', { name: 'Code' })
  ).not.toBeInTheDocument()
})

test('an admin whose group has no model gets a link to the channels', async () => {
  await renderChat({ role: ROLE.ADMIN, models: [] })

  const notice = await screen.findByRole('alert')
  expect(notice).toHaveTextContent(
    'No enabled channel offers a model to the chosen group.'
  )
  expect(
    within(notice).getByRole('link', { name: 'Open Channels' })
  ).toHaveAttribute('href', '/channels')
})

test('another group is suggested only when one of them has models', async () => {
  await renderChat({ role: ROLE.USER, models: [], otherGroupModels: ['gpt-b'] })
  const notice = await screen.findByRole('alert')
  await vi.waitFor(() =>
    expect(notice).toHaveTextContent(
      'You can also choose another group in the model selector.'
    )
  )
  cleanup()
  vi.mocked(api.get).mockClear()

  await renderChat({ role: ROLE.USER, models: [], otherGroupModels: [] })
  const emptyNotice = await screen.findByRole('alert')
  await vi.waitFor(() =>
    expect(api.get).toHaveBeenCalledWith('/api/user/models', {
      params: { group: '' },
    })
  )
  expect(emptyNotice).not.toHaveTextContent('another group')
})

test('without a model the whole composer is locked, so nothing looks usable', async () => {
  const { post } = await renderChat({ role: ROLE.USER, models: [] })
  await screen.findByRole('alert')
  const field = screen.getByRole('textbox', { name: 'Ask anything' })
  await vi.waitFor(() => expect(field).toBeDisabled())

  expect(screen.getByRole('button', { name: 'Attach images' })).toBeDisabled()
  expect(screen.getByRole('button', { name: 'Web search' })).toBeDisabled()
  expect(
    screen.getByRole('button', { name: /^Parameters, \d+ enabled$/ })
  ).toBeDisabled()
  // The footer holds one Send button and one model selector per layout,
  // phone and desktop.
  for (const send of screen.getAllByRole('button', { name: /Send/ })) {
    expect(send).toBeDisabled()
  }
  for (const selector of screen.getAllByRole('combobox')) {
    expect(selector).toBeDisabled()
  }
  expect(SSE).not.toHaveBeenCalled()
  expect(post).not.toHaveBeenCalled()
})

test('the model selector stays open when another group has models to switch to', async () => {
  await renderChat({ role: ROLE.USER, models: [], otherGroupModels: ['gpt-b'] })
  const notice = await screen.findByRole('alert')
  await vi.waitFor(() =>
    expect(notice).toHaveTextContent('choose another group')
  )
  expect(screen.getByRole('textbox', { name: 'Ask anything' })).toBeDisabled()
  for (const selector of screen.getAllByRole('combobox')) {
    expect(selector).toBeEnabled()
  }
})

test('a starter prompt sends once the group has a model', async () => {
  const user = userEvent.setup()
  await renderChat({ role: ROLE.USER, models: ['gpt-a'] })

  const prompt = await screen.findByRole('button', { name: 'Code' })
  await vi.waitFor(() => expect(prompt).toBeEnabled())
  await user.click(prompt)

  expect(screen.queryByText('No models available')).not.toBeInTheDocument()
  expect(
    screen.queryByRole('region', { name: 'Start a new chat' })
  ).not.toBeInTheDocument()
  await vi.waitFor(() => expect(SSE).toHaveBeenCalledTimes(1))
  const request = vi.mocked(SSE).mock.calls[0][1] as { payload: string }
  expect(JSON.parse(request.payload)).toMatchObject({ model: 'gpt-a' })
})
