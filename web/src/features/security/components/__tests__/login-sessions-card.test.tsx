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
import { render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeEach, expect, test, vi } from 'vitest'

import {
  loadMessages,
  saveMessages,
} from '@/features/playground/lib/storage/storage'
import { api } from '@/lib/api'
import { useAuthStore, type LoginSession } from '@/stores/auth-store'

import { LoginSessionsCard } from '../login-sessions-card'

const { navigate } = vi.hoisted(() => ({ navigate: vi.fn() }))
vi.mock('@tanstack/react-router', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@tanstack/react-router')>()),
  useNavigate: () => navigate,
}))

const currentSession: LoginSession = {
  sid: 'session-7',
  current: true,
  login_method: 'password',
  ip: '127.0.0.1',
  user_agent: 'test',
  created_at: 100,
  last_active_at: 100,
  expires_at: 1000,
}

beforeEach(() => {
  localStorage.clear()
  useAuthStore.getState().auth.setBundle({
    access_token: 'access-token',
    token_type: 'Bearer',
    access_expires_at: Math.floor(Date.now() / 1000) + 600,
    user: { id: 7, username: 'shared-device-user', role: 1 },
    session: currentSession,
  })
  saveMessages([
    {
      key: 'private-chat',
      from: 'user',
      versions: [{ id: 'private-version', content: 'My private question' }],
    },
  ])
  vi.spyOn(api, 'get').mockResolvedValue({
    data: { success: true, data: [currentSession] },
  })
  vi.spyOn(api, 'delete').mockResolvedValue({ data: { success: true } })
})

afterEach(() => {
  navigate.mockReset()
  vi.restoreAllMocks()
  localStorage.clear()
  useAuthStore.getState().auth.reset('idle')
})

test('signing out this device removes the user’s chat history from it', async () => {
  const user = userEvent.setup()
  render(
    <QueryClientProvider client={new QueryClient()}>
      <LoginSessionsCard />
    </QueryClientProvider>
  )

  await user.click(await screen.findByRole('button', { name: 'Sign out' }))
  const dialog = await screen.findByRole('alertdialog')
  await user.click(within(dialog).getByRole('button', { name: 'Sign out' }))

  await waitFor(() =>
    expect(navigate).toHaveBeenCalledWith({ to: '/sign-in', replace: true })
  )
  useAuthStore.getState().auth.setUser({ id: 7, username: 'u', role: 1 })
  expect(loadMessages()).toBeNull()
})
