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
import { act, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, expect, it, vi } from 'vitest'

import { ThemeProvider, useTheme } from '@/context/theme-provider'

import {
  accentSeriesColors,
  chartSeriesColors,
  entitySeriesSlots,
  useChartTheme,
} from '../use-chart-theme'

const themeManager = vi.hoisted(() => ({
  registerTheme: vi.fn(),
  setCurrentTheme: vi.fn(),
}))

vi.mock('@visactor/vchart', () => ({ ThemeManager: themeManager }))

// jsdom neither computes custom properties nor has a canvas, so the token
// lookup is replaced at that boundary with the theme class it would read.
vi.mock('@/lib/theme-color', () => ({
  resolveThemeColor: (variable: string) =>
    `${document.documentElement.classList.contains('dark') ? 'dark' : 'light'}:${variable}`,
}))

function Probe() {
  const chart = useChartTheme()
  const theme = useTheme()
  return (
    <div>
      <output>{chart.themeReady ? chart.colors.series.join(' ') : ''}</output>
      <button type='button' onClick={() => theme.setTheme('dark')}>
        dark
      </button>
    </div>
  )
}

beforeEach(() => {
  localStorage.clear()
  themeManager.registerTheme.mockClear()
  themeManager.setCurrentTheme.mockClear()
})

it('registers a chart theme built from the design tokens and makes it current', async () => {
  render(
    <ThemeProvider defaultTheme='light'>
      <Probe />
    </ThemeProvider>
  )

  await waitFor(() =>
    expect(themeManager.setCurrentTheme).toHaveBeenLastCalledWith(
      'supermind-light'
    )
  )
  const [name, theme] = themeManager.registerTheme.mock.calls.at(-1) ?? []
  expect(name).toBe('supermind-light')
  const scheme = theme.colorScheme.default
  expect(scheme.dataScheme[0].scheme).toEqual(
    Array.from({ length: 8 }, (_, index) => `light:--chart-${index + 1}`)
  )
  expect(scheme.palette.axisLabelFontColor).toBe('light:--chart-axis')
  expect(scheme.palette.axisGridColor).toBe('light:--chart-grid')
  expect(scheme.palette.primaryFontColor).toBe('light:--foreground')
  expect(screen.getByRole('status')).toHaveTextContent('light:--chart-1')
})

it('registers the theme again with the new token values when the app theme changes', async () => {
  const user = userEvent.setup()
  render(
    <ThemeProvider defaultTheme='light'>
      <Probe />
    </ThemeProvider>
  )
  await waitFor(() =>
    expect(themeManager.setCurrentTheme).toHaveBeenLastCalledWith(
      'supermind-light'
    )
  )

  await act(() => user.click(screen.getByRole('button', { name: 'dark' })))

  await waitFor(() =>
    expect(themeManager.setCurrentTheme).toHaveBeenLastCalledWith(
      'supermind-dark'
    )
  )
  const [name, theme] = themeManager.registerTheme.mock.calls.at(-1) ?? []
  expect(name).toBe('supermind-dark')
  expect(theme.colorScheme.default.dataScheme[0].scheme[0]).toBe(
    'dark:--chart-1'
  )
  expect(screen.getByRole('status')).toHaveTextContent('dark:--chart-1')
})

it('repeats the series hues at half strength once, then falls back to the neutral colour', () => {
  const series = ['rgba(10, 20, 30, 1.00)', 'rgb(40, 50, 60)']
  const rest = 'rgba(1, 2, 3, 1.00)'

  expect(chartSeriesColors(series, 6, rest)).toEqual([
    'rgba(10, 20, 30, 1.00)',
    'rgb(40, 50, 60)',
    'rgba(10, 20, 30, 0.5)',
    'rgba(40, 50, 60, 0.5)',
    rest,
    rest,
  ])
  expect(chartSeriesColors([], 3, rest)).toEqual([])
})

it('gives the leader the accent and steps the rest down through the neutral, repeating the steps', () => {
  const accent = 'rgba(200, 10, 90, 1.00)'
  const neutral = 'rgba(100, 100, 110, 1.00)'

  expect(accentSeriesColors(accent, neutral, 7)).toEqual([
    accent,
    'rgba(100, 100, 110, 0.62)',
    'rgba(100, 100, 110, 0.44)',
    'rgba(100, 100, 110, 0.3)',
    'rgba(100, 100, 110, 0.2)',
    'rgba(100, 100, 110, 0.62)',
    'rgba(100, 100, 110, 0.44)',
  ])
  expect(accentSeriesColors('', neutral, 3)).toEqual([])
})

it('gives a name the same colour slot wherever it ranks', () => {
  const slots = 8
  const [alone] = entitySeriesSlots(['OpenAI'], slots)

  expect(alone).toBeLessThan(slots)
  expect(entitySeriesSlots(['Anthropic', 'Google', 'OpenAI'], slots)[2]).toBe(
    alone
  )
})

it('moves a name whose slot is taken to the next free one, and past both tiers to the neutral index', () => {
  const names = Array.from({ length: 5 }, (_, index) => `vendor-${index}`)
  const assigned = entitySeriesSlots(names, 2)

  expect(new Set(assigned.slice(0, 4)).size).toBe(4)
  expect(assigned.slice(0, 4).every((slot) => slot < 4)).toBe(true)
  expect(assigned[4]).toBe(4)
})
