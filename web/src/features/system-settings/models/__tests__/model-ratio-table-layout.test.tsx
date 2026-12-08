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
import { afterEach, expect, it, vi } from 'vitest'

import { api } from '@/lib/api'

import { ModelRatioVisualEditor } from '../model-ratio-visual-editor'

let client: QueryClient | undefined

afterEach(() => {
  client?.clear()
  localStorage.clear()
  vi.restoreAllMocks()
})

async function renderEditor() {
  vi.spyOn(api, 'get').mockImplementation(async (url) => {
    if (url === '/api/pricing') {
      return { data: { success: true, data: [], vendors: [] } }
    }
    if (url === '/api/option/model_pricing') {
      return {
        data: {
          success: true,
          data: { entries: [], options: {}, empty_version: '' },
        },
      }
    }
    return { data: { success: true, data: {} } }
  })
  const billingMode = JSON.stringify({ 'gpt-4.1-mini': 'tiered_expr' })
  const billingExpr = JSON.stringify({
    'gpt-4.1-mini': 'tier("base", p * 0.4)',
  })
  client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  render(
    <QueryClientProvider client={client}>
      <ModelRatioVisualEditor
        savedBillingMode={billingMode}
        savedBillingExpr={billingExpr}
        savedPluginBillingExpr='{}'
        billingMode={billingMode}
        billingExpr={billingExpr}
        pluginBillingExpr='{}'
        onChange={vi.fn()}
        onSave={vi.fn()}
        isSaving={false}
      />
    </QueryClientProvider>
  )
  const queryClient = client
  await waitFor(() => expect(queryClient.isFetching()).toBe(0))
}

it('sizes every visible column so the model table fits its pane without scrolling sideways', async () => {
  await renderEditor()

  const table = await screen.findByRole('table')
  const headers = within(table).getAllByRole('columnheader')
  expect(table.querySelectorAll('colgroup > col')).toHaveLength(headers.length)
})

it('repeats the price summary under the model name for a pane too narrow for its column', async () => {
  await renderEditor()

  const row = (await screen.findByText('gpt-4.1-mini')).closest('tr')
  if (!row) throw new Error('the model row is not rendered')
  // The summary column and the line under the name are both rendered; a
  // container query on the pane shows exactly one of them.
  expect(within(row).getByText('Price tiers: 1')).toBeInTheDocument()
  expect(
    within(row).getByText('Price tiers: 1 · Expression based')
  ).toBeInTheDocument()
})
