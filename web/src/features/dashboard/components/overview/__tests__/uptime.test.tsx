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
import { onlineManager, QueryClientProvider } from '@tanstack/react-query'
import { act, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { expect, it, vi } from 'vitest'

import { api } from '@/lib/api'
import { createAppQueryClient } from '@/lib/query-client'

import { UptimePanel } from '../uptime-panel'

it('displays the current monitor state separately from historical uptime', async () => {
  // Base UI reads viewport animations when its scroll area first receives data.
  const animationApi = Object.getOwnPropertyDescriptor(
    HTMLElement.prototype,
    'getAnimations'
  )
  Object.defineProperty(HTMLElement.prototype, 'getAnimations', {
    configurable: true,
    value: () => [],
  })
  vi.spyOn(api, 'get').mockResolvedValueOnce({
    data: {
      success: true,
      data: [
        {
          categoryName: 'API',
          monitors: [
            { name: 'Gateway', group: 'Relay', status: 3, uptime: 0.9995 },
          ],
        },
      ],
    },
  })
  const client = createAppQueryClient()
  try {
    render(
      <QueryClientProvider client={client}>
        <UptimePanel />
      </QueryClientProvider>
    )
    expect(await screen.findByText('Gateway')).toBeVisible()
    expect(screen.getByText('Maintenance')).toBeVisible()
    expect(screen.getByText('99.95%')).toBeVisible()
    // Overview panels sit directly under the page's h1 (axe heading-order).
    expect(
      screen.getByRole('heading', { name: 'Uptime', level: 2 })
    ).toBeVisible()
    expect(screen.getByRole('heading', { name: 'API', level: 3 })).toBeVisible()
  } finally {
    client.clear()
    if (animationApi) {
      Object.defineProperty(
        HTMLElement.prototype,
        'getAnimations',
        animationApi
      )
    } else Reflect.deleteProperty(HTMLElement.prototype, 'getAnimations')
  }
})

it.each(['business rejection', 'HTTP 500'] as const)(
  'keeps %s local and lets Refresh retry the uptime request',
  async (failure) => {
    const get = vi.spyOn(api, 'get')
    if (failure === 'HTTP 500') {
      get.mockRejectedValueOnce({ response: { status: 500 } })
    } else {
      get.mockResolvedValueOnce({
        data: { success: false, message: 'Offline' },
      })
    }
    get.mockResolvedValueOnce({ data: { success: true, data: [] } })
    const redirect = vi.fn()
    const client = createAppQueryClient(redirect)
    render(
      <QueryClientProvider client={client}>
        <UptimePanel />
      </QueryClientProvider>
    )
    expect(await screen.findByRole('alert')).toHaveTextContent('Failed to load')
    expect(redirect).not.toHaveBeenCalled()
    expect(
      screen.queryByText('No uptime monitoring configured')
    ).not.toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: 'Refresh' }))
    expect(
      await screen.findByText('No uptime monitoring configured')
    ).toBeVisible()
    client.clear()
  }
)

it('shows loading for a paused first request until reconnect confirms there are no monitors', async () => {
  vi.spyOn(api, 'get').mockResolvedValue({ data: { success: true, data: [] } })
  const client = createAppQueryClient()
  onlineManager.setOnline(false)
  try {
    render(
      <QueryClientProvider client={client}>
        <UptimePanel />
      </QueryClientProvider>
    )
    expect(screen.getByRole('status')).toHaveTextContent('Loading...')
    act(() => onlineManager.setOnline(true))
    expect(
      await screen.findByText('No uptime monitoring configured')
    ).toBeVisible()
  } finally {
    client.clear()
    onlineManager.setOnline(true)
  }
})
