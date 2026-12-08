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
import { act, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, expect, test, vi } from 'vitest'

import { api } from '@/lib/api'
import { formatQuota } from '@/lib/format'
import { STATUS_QUERY_KEY } from '@/lib/status-query'

import { Wallet } from '..'

const BALANCE = 1000
const RETRY_DELAY_MS = 60_000
const REDEEMED = 500
const BALANCE_AFTER_REDEMPTION = BALANCE + REDEEMED

const PLAN = {
  plan: {
    id: 1,
    title: 'Standard',
    price_amount: 1,
    duration_value: 1,
    duration_unit: 'month',
  },
}

function deferred<T>() {
  let resolve!: (value: T) => void
  let reject!: (reason: unknown) => void
  const promise = new Promise<T>((res, rej) => {
    resolve = res
    reject = rej
  })
  return { promise, resolve, reject }
}

// Every endpoint answers at once unless the test passes a promise for it.
function renderWallet(
  overrides: Record<string, unknown> = {},
  retry: false | number = false
) {
  const responses: Record<string, unknown> = {
    '/api/status': { show_wallet_referrals: true },
    '/api/user/self': { quota: BALANCE, used_quota: 0, request_count: 0 },
    '/api/user/aff': 'invite',
    '/api/user/topup/info': { min_topup: 1 },
    '/api/subscription/plans': [PLAN],
    '/api/subscription/self': {},
    ...overrides,
  }
  vi.spyOn(api, 'get').mockImplementation(async (url) => ({
    data: { success: true, data: await responses[url] },
  }))
  // The top-up form prices its default amount as soon as it has the config.
  vi.spyOn(api, 'post').mockResolvedValue({ data: { success: true, data: 1 } })
  queryClient = new QueryClient({
    // A retry waits far past the test, so a failed read stays retrying.
    defaultOptions: { queries: { retry, retryDelay: RETRY_DELAY_MS } },
  })
  render(
    <QueryClientProvider client={queryClient}>
      <Wallet />
    </QueryClientProvider>
  )
}

function statsList() {
  return screen.getByText('Current Balance').closest('dl')
}

let queryClient: QueryClient | undefined

afterEach(async () => {
  await queryClient?.cancelQueries()
  queryClient?.clear()
  vi.restoreAllMocks()
})

test('the cards wait for every first answer and then appear together', async () => {
  const plans = deferred<unknown>()
  renderWallet({ '/api/subscription/plans': plans.promise })

  // Every read starts at once, the referral code included.
  await vi.waitFor(() => expect(api.get).toHaveBeenCalledWith('/api/user/aff'))
  expect(api.get).toHaveBeenCalledWith('/api/user/self', expect.anything())
  expect(api.get).toHaveBeenCalledWith(
    '/api/user/topup/info',
    expect.anything()
  )
  expect(api.get).toHaveBeenCalledWith('/api/subscription/self')
  // Answered reads do not show their card while the plans are pending: the
  // plans decide whether the funding column keeps half the width.
  expect(statsList()).toHaveAttribute('aria-busy', 'true')
  expect(screen.queryByText('Add Funds')).not.toBeInTheDocument()
  expect(screen.queryByText('Referral Program')).not.toBeInTheDocument()

  await act(async () => plans.resolve([PLAN]))

  expect(
    await screen.findByRole('heading', { name: 'Add Funds' })
  ).toBeVisible()
  expect(
    screen.getByRole('heading', { name: 'Referral Program' })
  ).toBeVisible()
  expect(
    screen.getByRole('heading', { name: 'Subscription Plans' })
  ).toBeVisible()
  expect(statsList()).not.toHaveAttribute('aria-busy')
  expect(screen.getByText(formatQuota(BALANCE))).toBeVisible()
})

test('without plans the funding column is the only one from its first render', async () => {
  const plans = deferred<unknown>()
  renderWallet({ '/api/subscription/plans': plans.promise })
  await vi.waitFor(() => expect(api.get).toHaveBeenCalledWith('/api/user/aff'))
  // No column is drawn beside a placeholder that would then disappear.
  expect(document.querySelector('#wallet-add-funds')).toBeNull()

  await act(async () => plans.resolve([]))

  const funds = (await screen.findByText('Add Funds')).closest(
    '#wallet-add-funds'
  )?.parentElement
  expect(funds?.parentElement?.children).toHaveLength(1)
  expect(screen.queryByText('Subscription Plans')).not.toBeInTheDocument()
})

test('reads that fail do not hold the cards back while they retry', async () => {
  const plans = deferred<unknown>()
  const code = deferred<unknown>()
  renderWallet(
    { '/api/subscription/plans': plans.promise, '/api/user/aff': code.promise },
    1
  )
  await vi.waitFor(() => expect(api.get).toHaveBeenCalledWith('/api/user/aff'))

  await act(async () => {
    plans.reject(new Error('offline'))
    code.reject(new Error('offline'))
  })

  expect(
    await screen.findByRole('heading', { name: 'Add Funds' })
  ).toBeVisible()
  // The referral card shows its content, not a placeholder, while it retries.
  expect(
    screen.getByRole('heading', { name: 'Referral Program' })
  ).toBeVisible()
  expect(screen.getByRole('textbox', { name: 'Referral link' })).toHaveValue('')
  expect(screen.queryByText('Subscription Plans')).not.toBeInTheDocument()
})

test('referrals turned on after the cards are shown do not hide them again', async () => {
  const code = deferred<unknown>()
  renderWallet({
    '/api/status': { show_wallet_referrals: false },
    '/api/user/aff': code.promise,
  })
  await screen.findByRole('heading', { name: 'Add Funds' })
  expect(api.get).not.toHaveBeenCalledWith('/api/user/aff')

  await act(async () => {
    queryClient?.setQueryData(STATUS_QUERY_KEY, {
      show_wallet_referrals: true,
    })
  })

  await vi.waitFor(() => expect(api.get).toHaveBeenCalledWith('/api/user/aff'))
  expect(screen.getByRole('heading', { name: 'Add Funds' })).toBeVisible()
  expect(statsList()).not.toHaveAttribute('aria-busy')
  await act(async () => code.resolve('invite'))
  expect(
    await screen.findByDisplayValue(
      `${window.location.origin}/sign-up?aff=invite`
    )
  ).toBeVisible()
})

test('refreshing the balance after a redemption keeps the numbers on screen', async () => {
  renderWallet()
  await screen.findByRole('heading', { name: 'Add Funds' })
  // From here on every balance read waits until the test answers it.
  const balanceReads: Array<ReturnType<typeof deferred<unknown>>> = []
  const answerAtOnce = vi.mocked(api.get).getMockImplementation()
  vi.mocked(api.get).mockImplementation(async (url, config) => {
    if (url !== '/api/user/self') return answerAtOnce?.(url, config)
    const read = deferred<unknown>()
    balanceReads.push(read)
    return { data: { success: true, data: await read.promise } }
  })
  vi.spyOn(api, 'post').mockResolvedValue({
    data: { success: true, data: REDEEMED },
  })
  let showedLoading = false
  const observer = new MutationObserver(() => {
    showedLoading ||= !!document.querySelector('[aria-busy="true"]')
  })
  observer.observe(document.body, {
    subtree: true,
    childList: true,
    attributes: true,
  })

  await userEvent.type(
    screen.getByPlaceholderText('Enter your redemption code'),
    'CODE'
  )
  await userEvent.click(screen.getByRole('button', { name: 'Redeem' }))
  await vi.waitFor(() => expect(balanceReads).toHaveLength(1))
  expect(screen.getByText(formatQuota(BALANCE))).toBeVisible()

  // One read refreshes the numbers in place.
  await act(async () =>
    balanceReads[0].resolve({
      quota: BALANCE_AFTER_REDEMPTION,
      used_quota: 0,
      request_count: 0,
    })
  )
  expect(
    await screen.findByText(formatQuota(BALANCE_AFTER_REDEMPTION))
  ).toBeVisible()
  observer.disconnect()
  expect(showedLoading).toBe(false)
})
