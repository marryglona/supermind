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
import { cleanup, render, screen } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'

import { ModelDetailsApi } from '../components/model-details-api'
import type { PricingModel } from '../types'

vi.mock('@/hooks/use-status', () => ({
  useStatus: () => ({ status: null, loading: false, error: null }),
}))

afterEach(cleanup)

// The server exposes no per-model limits to clients, so the API tab must not
// show request or token limits it cannot know.
it('shows no rate limits on the API tab', () => {
  const model = {
    model_name: 'gpt-4o-mini',
    supported_endpoint_types: ['openai'],
    enable_groups: ['default', 'vip'],
  } as PricingModel
  render(
    <ModelDetailsApi
      model={model}
      endpointMap={{ openai: { path: '/v1/chat/completions', method: 'POST' } }}
    />
  )

  expect(screen.getByText('Code samples')).toBeInTheDocument()
  expect(screen.queryByText('Rate limits')).not.toBeInTheDocument()
  expect(screen.queryByRole('columnheader', { name: 'RPM' })).toBeNull()
})
