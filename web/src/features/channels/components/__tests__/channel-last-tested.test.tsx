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
import { createInstance } from 'i18next'
import { I18nextProvider } from 'react-i18next'
import { afterEach, beforeEach, expect, test, vi } from 'vitest'

import { api } from '@/lib/api'

import type { Channel } from '../../types'
import { ChannelsProvider } from '../channels-provider'
import { ChannelsTable } from '../channels-table'

const HOUR = 3600
const clients: QueryClient[] = []

function channelTestedHoursAgo(hours: number): Channel {
  return {
    id: 7,
    type: 1,
    key: '',
    status: 1,
    name: 'Primary OpenAI account',
    created_time: 0,
    test_time: Math.floor(Date.now() / 1000) - hours * HOUR,
    response_time: 0,
    other: '',
    balance: 0,
    balance_updated_time: 0,
    models: 'gpt-4o',
    group: 'default',
    used_quota: 0,
    other_info: '',
    remark: '',
    max_input_tokens: 0,
    channel_info: {
      is_multi_key: false,
      multi_key_size: 0,
      multi_key_polling_index: 0,
      multi_key_mode: 'random',
    },
    settings: '{}',
  }
}

beforeEach(() => {
  vi.spyOn(window, 'scrollTo').mockImplementation(() => {})
  localStorage.clear()
})

afterEach(() => {
  cleanup()
  localStorage.clear()
  clients.splice(0).forEach((client) => client.clear())
  vi.restoreAllMocks()
})

async function renderChannels(language: string, channel: Channel) {
  const i18n = createInstance()
  await i18n.init({
    lng: language,
    resources: { [language]: { translation: {} } },
    initAsync: false,
  })
  vi.spyOn(api, 'get').mockImplementation(async (url) => {
    if (url === '/api/channel') {
      return {
        data: {
          success: true,
          data: { items: [channel], total: 1, type_counts: {} },
        },
      }
    }
    return { data: { success: true, data: ['default'] } }
  })
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  clients.push(client)
  const root = createRootRoute()
  const auth = createRoute({ getParentRoute: () => root, id: '_authenticated' })
  const channelsRoute = createRoute({
    getParentRoute: () => auth,
    path: 'channels/',
    component: () => (
      <ChannelsProvider>
        <ChannelsTable />
      </ChannelsProvider>
    ),
  })
  const router = createRouter({
    routeTree: root.addChildren([auth.addChildren([channelsRoute])]),
    history: createMemoryHistory({ initialEntries: ['/channels/'] }),
  })
  await router.load()
  render(
    <I18nextProvider i18n={i18n}>
      <QueryClientProvider client={client}>
        <RouterProvider router={router} />
      </QueryClientProvider>
    </I18nextProvider>
  )
  const name = await screen.findByText(channel.name)
  return name.closest<HTMLElement>('[data-slot=data-table-card]') as HTMLElement
}

// The short style keeps the cell narrow; the narrow style would write the
// Russian past as a minus sign («-9 ч»).
test.each([
  ['ru', '9 ч назад'],
  ['en', '9 hr. ago'],
])(
  'the last test of a channel tested 9 hours ago reads in %s as %s',
  async (language, expected) => {
    const card = await renderChannels(language, channelTestedHoursAgo(9))

    const lastTested = within(card).getByText('Last Tested', {
      selector: 'dt',
    })
    expect(lastTested.nextElementSibling).toHaveTextContent(expected)
  }
)
