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
import { cleanup, render, screen } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'

import { api } from '@/lib/api'

import { MissingModelsDialog } from '../components/dialogs/missing-models-dialog'
import { ModelsProvider } from '../components/models-provider'

afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
})

it('lists the models no metadata describes, counting name rules as the catalog does', async () => {
  const get = vi.spyOn(api, 'get').mockImplementation(async (url, config) => {
    if (url !== '/api/models/missing') throw new Error(`unexpected ${url}`)
    const params = (config as { params?: { match_rules?: boolean } }).params
    // "gpt-5.1" has no exact record, but a "gpt-" prefix rule describes it.
    const data = params?.match_rules ? ['qwen3-max'] : ['gpt-5.1', 'qwen3-max']
    return { data: { success: true, data } }
  })
  render(
    <QueryClientProvider
      client={
        new QueryClient({ defaultOptions: { queries: { retry: false } } })
      }
    >
      <ModelsProvider>
        <MissingModelsDialog open onOpenChange={() => {}} />
      </ModelsProvider>
    </QueryClientProvider>
  )

  expect(await screen.findByText('qwen3-max')).toBeInTheDocument()
  expect(screen.queryByText('gpt-5.1')).not.toBeInTheDocument()
  expect(get).toHaveBeenCalledWith('/api/models/missing', {
    params: { match_rules: true },
  })
})
