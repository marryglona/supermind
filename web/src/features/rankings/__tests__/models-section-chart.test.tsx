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
import { render, waitFor } from '@testing-library/react'
import i18next from 'i18next'
import { afterEach, expect, test, vi } from 'vitest'

import { MarketShareSection } from '../components/market-share-section'
import { ModelsSection } from '../components/models-section'

type Spec = Record<string, unknown> & {
  color?: { range?: string[] }
  tooltip?: { mark: { content: Array<{ key: (d: object) => string }> } }
}

const drawn = vi.hoisted(() => ({ specs: [] as Spec[] }))
const accent = 'rgba(200, 0, 80, 1.00)'

vi.mock('@visactor/react-vchart', () => ({
  VChart: (props: { spec: Spec }) => {
    drawn.specs.push(props.spec)
    return null
  },
}))
// jsdom computes no theme colours, so the hook hands the spec real ones.
vi.mock('@/lib/use-chart-theme', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@/lib/use-chart-theme')>()),
  useChartTheme: () => ({
    resolvedTheme: 'light',
    themeName: 'supermind-light',
    themeReady: true,
    colors: {
      series: [accent, 'rgba(1, 1, 1, 1.00)'],
      other: 'rgba(9, 9, 9, 1.00)',
      neutral: 'rgba(5, 5, 5, 1.00)',
      text: 'rgba(0, 0, 0, 1.00)',
      grid: 'rgba(7, 7, 7, 1.00)',
      surface: 'rgba(8, 8, 8, 1.00)',
      axis: 'rgba(6, 6, 6, 1.00)',
      danger: '',
      warning: '',
      success: '',
    },
  }),
}))

afterEach(async () => {
  i18next.removeResourceBundle('ru', 'translation')
  drawn.specs.length = 0
  await i18next.changeLanguage('en')
})

const point = { ts: '2026-12-08T00:00:00Z', label: 'Dec 8', tokens: 10 }

test('draws the Top Models chart with a legend and the leading model in the accent', async () => {
  render(
    <ModelsSection
      period='week'
      rows={[]}
      history={{
        buckets: 1,
        points: [{ ...point, model: 'alpha', vendor: 'A' }],
        models: [{ name: 'alpha', vendor: 'A', total: 10 }],
      }}
    />
  )

  await waitFor(() => expect(drawn.specs.length).toBeGreaterThan(0))
  const spec = drawn.specs.at(-1)
  expect(spec?.legends).toMatchObject({ visible: true, selectMode: 'single' })
  expect(spec?.color?.range?.[0]).toBe(accent)
  expect(spec?.theme).toBe('supermind-light')
})

test('names the server’s vendor placeholders in the reader’s language in the Market Share tooltip', async () => {
  i18next.addResourceBundle('ru', 'translation', {
    Other: 'Другое',
    Unknown: 'Неизвестно',
  })
  await i18next.changeLanguage('ru')
  render(
    <MarketShareSection
      period='week'
      rows={[]}
      history={{
        buckets: 1,
        points: [
          { ...point, vendor: 'OpenAI', share: 0.5 },
          { ...point, vendor: 'Unknown', share: 0.3 },
          { ...point, vendor: 'Others', share: 0.2 },
        ],
        vendors: [
          { name: 'OpenAI', total: 5, share: 0.5 },
          { name: 'Unknown', total: 3, share: 0.3 },
          { name: 'Others', total: 2, share: 0.2 },
        ],
      }}
    />
  )

  await waitFor(() => expect(drawn.specs.length).toBeGreaterThan(0))
  const name = drawn.specs.at(-1)?.tooltip?.mark.content[0].key
  expect(
    ['OpenAI', 'Unknown', 'Others'].map((vendor) => name?.({ vendor }))
  ).toEqual(['OpenAI', 'Неизвестно', 'Другое'])
})
