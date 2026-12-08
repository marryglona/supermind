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
import { act, cleanup, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, expect, test, vi } from 'vitest'

import type { UserProfile } from '@/features/profile/types'
import { api } from '@/lib/api'
import { STATUS_QUERY_KEY } from '@/lib/status-query'
import { useAuthStore } from '@/stores/auth-store'

import { Security } from '..'

vi.mock('@tanstack/react-router', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@tanstack/react-router')>()),
  useNavigate: () => vi.fn(),
}))

const RETRY_DELAY_MS = 60_000

const profile = {
  id: 1,
  username: 'alice',
  display_name: 'Alice',
  role: 1,
  has_password: true,
} as UserProfile

const session = {
  sid: 'session-1',
  current: true,
  login_method: 'password',
  ip: '127.0.0.1',
  user_agent: 'test',
  created_at: 100,
  last_active_at: 100,
  expires_at: 1000,
}

const reads = [
  '/api/user/self',
  '/api/user/sessions',
  '/api/user/access_tokens',
  '/api/user/access_tokens/catalog',
  '/api/user/2fa/status',
]

function deferred<T>() {
  let resolve!: (value: T) => void
  const promise = new Promise<T>((done) => {
    resolve = done
  })
  return { promise, resolve }
}

let queryClient: QueryClient | undefined

// Every read answers at once unless the test passes a promise for it.
function renderSecurity(overrides: Record<string, unknown> = {}) {
  const responses: Record<string, unknown> = {
    '/api/user/self': { success: true, data: profile },
    '/api/user/sessions': { success: true, data: [session] },
    '/api/user/access_tokens': { success: true, data: { items: [] } },
    '/api/user/access_tokens/catalog': {
      success: true,
      data: { groups: [], max_tokens: 20, default_expiry_days: 30 },
    },
    '/api/user/2fa/status': {
      success: true,
      data: { enabled: false, locked: false, backup_codes_remaining: 0 },
    },
    ...overrides,
  }
  vi.spyOn(api, 'get').mockImplementation(async (url) => ({
    data: await responses[url],
  }))
  queryClient ??= new QueryClient({
    // A retry waits far past the test, so a failed read stays retrying.
    defaultOptions: { queries: { retry: 1, retryDelay: RETRY_DELAY_MS } },
  })
  queryClient.setQueryData(STATUS_QUERY_KEY, {
    telegram_oauth: false,
    email_delivery_configured: true,
  })
  return render(
    <QueryClientProvider client={queryClient}>
      <Security />
    </QueryClientProvider>
  )
}

beforeEach(() => {
  useAuthStore.getState().auth.setUser(profile)
})

afterEach(async () => {
  // Unmount first: a mounted page would read the cleared cache again.
  cleanup()
  await queryClient?.cancelQueries()
  queryClient?.clear()
  queryClient = undefined
  vi.restoreAllMocks()
  useAuthStore.getState().auth.reset()
})

test('every read starts at once and the panels appear together', async () => {
  const profileAnswer = deferred<unknown>()
  const twoFA = deferred<unknown>()
  renderSecurity({
    '/api/user/self': profileAnswer.promise,
    '/api/user/2fa/status': twoFA.promise,
  })

  // No read waits for the profile, two-factor status included.
  await vi.waitFor(() =>
    expect(vi.mocked(api.get).mock.calls.map(([url]) => url)).toEqual(
      expect.arrayContaining(reads)
    )
  )
  await act(async () => profileAnswer.resolve({ success: true, data: profile }))

  // Answered reads do not show their panels while one is pending: each panel
  // would push the next one down as its answer arrived.
  expect(screen.getByRole('status', { name: 'Loading...' })).toBeVisible()
  expect(screen.queryByRole('button', { name: 'Change Password' })).toBeNull()
  expect(screen.queryByText('Login sessions')).toBeNull()

  await act(async () =>
    twoFA.resolve({
      success: true,
      data: { enabled: false, locked: false, backup_codes_remaining: 0 },
    })
  )

  expect(
    await screen.findByRole('button', { name: 'Change Password' })
  ).toBeVisible()
  expect(screen.getByText('Account Bindings')).toBeVisible()
  expect(screen.getByText('Login sessions')).toBeVisible()
  expect(screen.getByText('Access tokens')).toBeVisible()
  expect(screen.getByText('No access tokens')).toBeVisible()
  expect(screen.getByText('Two-Factor Authentication')).toBeVisible()
  expect(screen.getByRole('button', { name: 'Enable' })).toBeVisible()
  expect(screen.queryByRole('status')).toBeNull()
})

test('the loading placeholder keeps the two columns of the page', () => {
  renderSecurity({ '/api/user/self': new Promise(() => undefined) })
  const placeholder = screen.getByRole('status', { name: 'Loading...' })
  expect(placeholder).toHaveClass(
    'grid',
    'xl:grid-cols-[minmax(0,1fr)_minmax(360px,0.46fr)]'
  )
  expect(placeholder.children).toHaveLength(2)
})

test('a read that failed once stops holding the page while it retries', async () => {
  renderSecurity({
    '/api/user/sessions': { success: false, message: 'Sessions are down' },
  })

  expect(
    await screen.findByRole('button', { name: 'Change Password' })
  ).toBeVisible()
  expect(screen.getByText('Two-Factor Authentication')).toBeVisible()
  // The sessions panel stays in its own loading state until the retry
  // answers: neither the list, the empty state nor the error is shown yet.
  expect(screen.getByText('Login sessions')).toBeVisible()
  expect(screen.queryByText('No active login sessions')).toBeNull()
  expect(screen.queryByText('Unable to load login sessions')).toBeNull()
  expect(screen.queryByRole('button', { name: 'Sign out' })).toBeNull()
})

test('a visit with answers in the cache shows the panels at once', async () => {
  const first = renderSecurity()
  expect(
    await screen.findByRole('button', { name: 'Change Password' })
  ).toBeVisible()
  first.unmount()

  renderSecurity({ '/api/user/2fa/status': new Promise(() => undefined) })

  // No placeholder frame: the cached answers render while they refresh.
  expect(screen.getByRole('button', { name: 'Change Password' })).toBeVisible()
  expect(screen.getByRole('button', { name: 'Enable' })).toBeVisible()
  expect(screen.queryByRole('status', { name: 'Loading...' })).toBeNull()
})

test('a refreshed two-factor status replaces the shown one without a loading state', async () => {
  renderSecurity()
  expect(await screen.findByRole('button', { name: 'Enable' })).toBeVisible()
  const twoFA = deferred<unknown>()
  vi.mocked(api.get).mockImplementation(async (url) => {
    if (url !== '/api/user/2fa/status') throw new Error(`Unexpected ${url}`)
    return { data: await twoFA.promise }
  })

  vi.mocked(api.get).mockClear()
  act(() => {
    void queryClient?.invalidateQueries({ queryKey: ['security', 'two-fa'] })
  })
  await vi.waitFor(() =>
    expect(api.get).toHaveBeenCalledWith(
      '/api/user/2fa/status',
      expect.anything()
    )
  )
  expect(screen.getByRole('button', { name: 'Enable' })).toBeVisible()

  await act(async () =>
    twoFA.resolve({
      success: true,
      data: { enabled: true, locked: false, backup_codes_remaining: 8 },
    })
  )
  expect(
    await screen.findByRole('button', { name: 'Disable 2FA' })
  ).toBeVisible()
  expect(screen.queryByRole('button', { name: 'Enable' })).toBeNull()
})
