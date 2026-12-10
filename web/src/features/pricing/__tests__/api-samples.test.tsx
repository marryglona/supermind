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
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it, vi } from 'vitest'

import { ModelDetailsApi } from '../components/model-details-api'
import type { PricingModel } from '../types'

vi.mock('@/hooks/use-status', () => ({
  useStatus: () => ({
    status: { server_address: 'https://gateway.test' },
    loading: false,
    error: null,
  }),
}))

afterEach(cleanup)

function pricingModel(
  modelName: string,
  endpointTypes: string[]
): PricingModel {
  return {
    model_name: modelName,
    supported_endpoint_types: endpointTypes,
  } as PricingModel
}

function renderApiTab(model: PricingModel) {
  return render(
    <ModelDetailsApi
      model={model}
      endpointMap={{
        'jina-rerank': { path: '/v1/rerank', method: 'POST' },
        embeddings: { path: '/v1/embeddings', method: 'POST' },
      }}
    />
  )
}

function parameterNames(): string[] {
  return screen
    .getAllByRole('row')
    .map((row) => row.querySelector('td:first-child code')?.textContent ?? '')
    .filter(Boolean)
}

describe('API tab of a rerank model', () => {
  const rerank = pricingModel('BAAI/bge-reranker-v2-m3', ['jina-rerank'])

  it('shows a rerank request in every sample language', async () => {
    const user = userEvent.setup()
    const { container } = renderApiTab(rerank)

    const samples = [
      ['cURL', 'curl https://gateway.test/v1/rerank'],
      ['Python', 'requests.post('],
      ['TypeScript', 'results: RerankResult[]'],
      ['JavaScript', 'console.log(data.results)'],
    ]
    for (const [label, marker] of samples) {
      await user.click(screen.getByRole('tab', { name: label }))
      const code = container.textContent ?? ''
      expect(code, label).toContain(marker)
      expect(code, label).toContain('https://gateway.test/v1/rerank')
      expect(code, label).toContain('query')
      expect(code, label).toContain('documents')
      expect(code, label).not.toContain('embeddings')
      expect(code, label).not.toContain('input')
    }
  })

  it('lists the rerank parameters', () => {
    renderApiTab(rerank)
    const names = parameterNames()
    expect(names).toEqual(
      expect.arrayContaining([
        'query',
        'documents',
        'top_n',
        'return_documents',
      ])
    )
    expect(names).not.toContain('input')
  })

  it('keeps the embedding sample and parameters for an embedding model', () => {
    const { container } = renderApiTab(
      pricingModel('text-embedding-3-small', ['embeddings'])
    )
    expect(container.textContent).toContain(
      'https://gateway.test/v1/embeddings'
    )
    expect(parameterNames()).toContain('input')
  })
})
