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
import type { ITheme } from '@visactor/vchart'
import { useEffect, useState } from 'react'

import { useTheme } from '@/context/theme-provider'
import { resolveThemeColor } from '@/lib/theme-color'

/** Colours a chart draws with, resolved from the design tokens for canvas. */
export type ChartColors = {
  /** The eight series colours, in slot order (`--chart-1` … `--chart-8`). */
  series: string[]
  /** Neutral for an aggregated remainder such as "Other". */
  other: string
  text: string
  axis: string
  grid: string
  /** The panel a chart sits on; outlines points so they read on any series. */
  surface: string
  success: string
  warning: string
  danger: string
}

const SERIES_SLOTS = 8

const EMPTY_CHART_COLORS: ChartColors = {
  series: [],
  other: '',
  text: '',
  axis: '',
  grid: '',
  surface: '',
  success: '',
  warning: '',
  danger: '',
}

let themeManagerPromise: Promise<
  (typeof import('@visactor/vchart'))['ThemeManager']
> | null = null

/**
 * Series colours for `count` series. Past the eight slots the hues repeat at
 * half strength, so a ninth series is still told apart from the first.
 */
export function chartSeriesColors(
  series: readonly string[],
  count: number
): string[] {
  if (series.length === 0) return []
  return Array.from({ length: count }, (_, index) => {
    const color = series[index % series.length]
    const tier = Math.floor(index / series.length) % 2
    return tier === 0 ? color : color.replace(/,\s*[\d.]+\)$/, ', 0.5)')
  })
}

function readChartColors(): ChartColors {
  const read = (variable: string) => resolveThemeColor(variable) ?? ''
  return {
    series: Array.from({ length: SERIES_SLOTS }, (_, index) =>
      read(`--chart-${index + 1}`)
    ),
    other: read('--subtle-foreground'),
    text: read('--foreground'),
    axis: read('--chart-axis'),
    grid: read('--chart-grid'),
    surface: read('--card'),
    success: read('--success'),
    warning: read('--warning'),
    danger: read('--destructive'),
  }
}

function buildChartTheme(colors: ChartColors): Partial<ITheme> {
  const read = (variable: string) => resolveThemeColor(variable) ?? ''
  const muted = read('--muted-foreground')
  const border = read('--border-strong')
  const popover = read('--popover')
  return {
    background: 'transparent',
    fontFamily: getComputedStyle(document.body).fontFamily || undefined,
    colorScheme: {
      default: {
        dataScheme: [
          { maxDomainLength: SERIES_SLOTS, scheme: colors.series },
          { scheme: chartSeriesColors(colors.series, SERIES_SLOTS * 2) },
        ],
        palette: {
          bandColor: colors.series[0],
          backgroundColor: colors.surface,
          borderColor: border,
          shadowColor: 'rgba(0, 0, 0, 0)',
          hoverBackgroundColor: read('--accent'),
          sliderRailColor: colors.grid,
          sliderHandleColor: colors.surface,
          sliderTrackColor: colors.series[0],
          popupBackgroundColor: popover,
          primaryFontColor: colors.text,
          secondaryFontColor: muted,
          tertiaryFontColor: colors.axis,
          axisLabelFontColor: colors.axis,
          disableFontColor: colors.axis,
          axisMarkerFontColor: colors.surface,
          axisGridColor: colors.grid,
          axisDomainColor: border,
          dataZoomHandleStrokeColor: muted,
          dataZoomChartColor: colors.grid,
          playerControllerColor: colors.series[0],
          scrollBarSliderColor: border,
          axisMarkerBackgroundColor: colors.text,
          markLabelBackgroundColor: popover,
          markLineStrokeColor: muted,
          dangerColor: colors.danger,
          warningColor: colors.warning,
          successColor: colors.success,
          infoColor: read('--info'),
          discreteLegendPagerTextColor: muted,
          discreteLegendPagerHandlerColor: muted,
          discreteLegendPagerHandlerDisableColor: colors.axis,
          emptyCircleColor: colors.grid,
          linearProgressTrackColor: colors.grid,
        },
      },
    },
  }
}

/**
 * Lazy-load VChart's `ThemeManager`, register a theme built from the design
 * tokens of the resolved app theme and make it current. Returns the resolved
 * colours for specs that set a colour themselves, and a flag consumers use to
 * defer rendering until the theme is ready.
 */
export function useChartTheme() {
  const { resolvedTheme } = useTheme()
  const [ready, setReady] = useState<{
    theme: string
    colors: ChartColors
  } | null>(null)

  useEffect(() => {
    let cancelled = false
    const updateTheme = async () => {
      if (!themeManagerPromise) {
        themeManagerPromise = import('@visactor/vchart').then(
          (m) => m.ThemeManager
        )
      }
      // The theme provider puts the light/dark class on <html> in an effect
      // that runs after this one; awaiting here reads the tokens after it.
      const ThemeManager = await themeManagerPromise
      if (cancelled) return
      const colors = readChartColors()
      const name = `supermind-${resolvedTheme}`
      ThemeManager.registerTheme(name, buildChartTheme(colors))
      ThemeManager.setCurrentTheme(name)
      setReady({ theme: resolvedTheme, colors })
    }
    updateTheme()
    return () => {
      cancelled = true
    }
  }, [resolvedTheme])

  const themeReady = ready?.theme === resolvedTheme
  return {
    resolvedTheme,
    /** The registered VChart theme a spec names to draw with these colours. */
    themeName: `supermind-${resolvedTheme}`,
    themeReady,
    colors: themeReady && ready ? ready.colors : EMPTY_CHART_COLORS,
  }
}
