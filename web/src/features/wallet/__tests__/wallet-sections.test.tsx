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
import { act, render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, expect, test, vi } from 'vitest'

import { api } from '@/lib/api'
import { STATUS_QUERY_KEY } from '@/lib/status-query'

import { Wallet } from '..'

function renderWallet(plans: string[], showReferrals = false) {
  const responses: Record<string, unknown> = {
    '/api/status': { show_wallet_referrals: showReferrals },
    '/api/user/self': { quota: 1000, aff_quota: 500000 },
    '/api/user/aff': 'invite',
    '/api/user/topup/info': { min_topup: 1 },
    '/api/subscription/plans': plans.map((title, i) => ({
      plan: {
        title,
        id: i + 1,
        price_amount: 1,
        duration_value: 1,
        duration_unit: 'month',
      },
    })),
    '/api/subscription/self': {},
    '/api/user/topup/self?p=1&page_size=10': { items: [], total: 0 },
  }
  vi.spyOn(api, 'get').mockImplementation(async (url) => ({
    data: { success: true, data: responses[url] },
  }))
  vi.spyOn(api, 'post').mockResolvedValue({
    data: { success: true, data: '1' },
  })
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  render(
    <QueryClientProvider client={client}>
      <Wallet />
    </QueryClientProvider>
  )
  return client
}

afterEach(() => {
  vi.restoreAllMocks()
  localStorage.removeItem('status')
})

test('a hidden referral section skips its request even with banked rewards and a stale local snapshot', async () => {
  localStorage.setItem(
    'status',
    JSON.stringify({ show_wallet_referrals: true })
  )
  const client = renderWallet(['Standard'])
  await screen.findByRole('heading', { name: 'Standard' })
  expect(screen.getByText('Add Funds')).toBeVisible()
  expect(screen.queryByText('Referral Program')).not.toBeInTheDocument()
  expect(api.get).not.toHaveBeenCalledWith('/api/user/aff')

  await act(async () => {
    client.setQueryData(STATUS_QUERY_KEY, { show_wallet_referrals: true })
  })
  const transfer = await screen.findByRole('button', {
    name: 'Transfer to Balance',
  })
  expect(
    screen.getByDisplayValue(`${window.location.origin}/sign-up?aff=invite`)
  ).toBeVisible()
  await userEvent.click(transfer)
  await screen.findByRole('dialog', { name: 'Transfer Rewards' })
  await act(async () => {
    client.setQueryData(STATUS_QUERY_KEY, { show_wallet_referrals: false })
  })
  await waitFor(() =>
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
  )
  expect(screen.queryByText('Referral Program')).not.toBeInTheDocument()
  expect(api.post).not.toHaveBeenCalledWith(
    '/api/user/aff_transfer',
    expect.anything()
  )
})

test('a large plan catalog opens in a compact grid and every plan can still be selected', async () => {
  const last = 'Enterprise'.repeat(14)
  renderWallet(['Starter', 'Standard', 'Professional', 'Business', last], true)
  const toggle = await screen.findByRole('button', {
    name: 'Show all plans (5)',
  })
  expect(toggle).toHaveAttribute('aria-expanded', 'false')
  expect(screen.getAllByRole('button', { name: 'Subscribe Now' })).toHaveLength(
    3
  )
  await userEvent.click(toggle)
  expect(toggle).toHaveAttribute('aria-expanded', 'true')
  const title = screen.getByRole('heading', { name: last })
  const referrals = await screen.findByRole('heading', {
    name: 'Referral Program',
  })
  const plansCard = screen
    .getByText('Subscription Plans', { exact: true })
    .closest('[data-slot="card"]')
  expect(plansCard).not.toBeNull()
  expect(
    referrals.compareDocumentPosition(plansCard as Element) &
      Node.DOCUMENT_POSITION_FOLLOWING
  ).toBeTruthy()
  expect(title).toHaveClass('wrap-anywhere')
  await userEvent.click(
    screen.getAllByRole('button', { name: 'Subscribe Now' })[4]
  )
  const dialog = await screen.findByRole('dialog', {
    name: 'Purchase Subscription',
  })
  expect(within(dialog).getByText(last)).toBeVisible()
})
