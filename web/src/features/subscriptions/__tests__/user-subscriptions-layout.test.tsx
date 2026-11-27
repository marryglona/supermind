import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { expect, test, vi } from 'vitest'

import { api } from '@/lib/api'

import { UserSubscriptionsDialog } from '../components/dialogs/user-subscriptions-dialog'

test('long plan names wrap while the actions menu keeps its own space', async () => {
  const title = 'Корпоративный'.repeat(10)
  vi.spyOn(api, 'get').mockImplementation(async (url) => ({
    data: { success: true, data: url.endsWith('/plans')
      ? [{ plan: { id: 1, title } }]
      : [{ subscription: { id: 5, plan_id: 1, status: 'active', end_time: 4102444800 } }] },
  }))
  render(<UserSubscriptionsDialog open onOpenChange={vi.fn()} user={{ id: 2 }} />)
  const table = await screen.findByRole('table')
  const actions = await within(table).findByRole('button', { name: 'Actions' })
  expect(table).toHaveClass('md:table-fixed')
  expect(within(table).getByText(title)).toHaveClass('wrap-anywhere')
  await userEvent.click(actions)
  expect(await screen.findByRole('menuitem', { name: 'Invalidate' })).toBeEnabled()
})
