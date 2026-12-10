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
import type { TFunction } from 'i18next'

import {
  dashboardChartLook,
  type DashboardChartColors,
} from '@/features/dashboard/lib/charts'

import type { ModelHistorySeries, RankingPeriod } from '../types'
import { formatTokens } from './format'

/** The server's name for the models past the top ten, added together. */
export const OTHER_MODELS = 'Others'

const HOUR_MS = 3_600_000
const DAY_MS = 24 * HOUR_MS

/** Length of one bar of each period (`rankingPeriodConfig` in `service/rankings.go`). */
const BUCKET_MS: Record<RankingPeriod, number> = {
  today: HOUR_MS,
  week: DAY_MS,
  month: DAY_MS,
  year: 7 * DAY_MS,
}

const TOOLTIP_MAX_ROWS = 10

type ChartPoint = {
  ts: string
  label: string
  model: string
  tokens: number
}

/** A legend entry as VChart hands it to `legends.data`. */
type LegendItem = { label: string; shape: Record<string, unknown> }

/** A tooltip row as VChart hands it to `updateContent`, swatch included. */
type TooltipRow = { key: string; value: string | number } & Record<
  string,
  unknown
>

/**
 * The bar label of the period that holds `now`, if the data reaches it:
 * that bar is still filling up, so it is drawn hatched and named so.
 */
export function openBucketLabel(
  history: ModelHistorySeries,
  period: RankingPeriod,
  now: number
): string | undefined {
  const last = history.points.reduce<(typeof history.points)[number] | null>(
    (latest, point) => (!latest || point.ts > latest.ts ? point : latest),
    null
  )
  if (!last) return undefined
  const start = Date.parse(last.ts)
  if (!Number.isFinite(start)) return undefined
  return now < start + BUCKET_MS[period] ? last.label : undefined
}

/**
 * The VChart spec of the "Top Models" chart: tokens by model over the
 * period, stacked with the largest model at the bottom. It ranks models, so
 * it follows the dashboard's accent scheme (web/AGENTS.md §3.10): the
 * leader takes the accent, the rest step down through the neutral, the
 * remainder past the top ten is the faintest, and a legend entry under the
 * pointer brings its model forward.
 */
export function buildModelHistorySpec(options: {
  history: ModelHistorySeries
  period: RankingPeriod
  colors: DashboardChartColors
  t: TFunction
  now: number
}) {
  const { history, period, colors, t } = options
  if (history.points.length === 0) return null

  const otherLabel = t('Other')
  const displayName = (model: string) =>
    model === OTHER_MODELS ? otherLabel : model
  const look = dashboardChartLook(colors)

  // The server lists the top models by total, largest first, then the
  // remainder; the stacks keep that order from the bottom up.
  const ranked = history.models
    .filter((model) => model.name !== OTHER_MODELS)
    .map((model) => model.name)
  const order = new Map(
    history.models.map((model, index) => [displayName(model.name), index])
  )
  const values: ChartPoint[] = history.points
    .map((point) => ({
      ts: point.ts,
      label: point.label,
      model: displayName(point.model),
      tokens: point.tokens,
    }))
    .sort(
      (a, b) =>
        a.ts.localeCompare(b.ts) ||
        (order.get(a.model) ?? Number.MAX_SAFE_INTEGER) -
          (order.get(b.model) ?? Number.MAX_SAFE_INTEGER)
    )

  const openLabel = openBucketLabel(history, period, options.now)
  const isOpen = (datum: Record<string, unknown>) =>
    openLabel !== undefined && datum?.label === openLabel

  return {
    type: 'bar' as const,
    data: [{ id: 'models-history', values }],
    xField: 'label',
    yField: 'tokens',
    seriesField: 'model',
    stack: true,
    color: look.colorFor(ranked, otherLabel),
    legends: {
      visible: true,
      selectMode: 'single',
      // VChart lists models as they first appear and draws each swatch like
      // the model's first bar, so a model first seen in the open period got
      // a hatched swatch: list them by rank, swatches plain.
      data: (items: LegendItem[]) =>
        [...items]
          .sort(
            (a, b) =>
              (order.get(a.label) ?? Number.MAX_SAFE_INTEGER) -
              (order.get(b.label) ?? Number.MAX_SAFE_INTEGER)
          )
          .map((item) => ({
            ...item,
            shape: { ...item.shape, texture: undefined },
          })),
    },
    ...look.legendHighlight,
    ...look.bandCrosshair,
    bar: {
      style: {
        ...look.separator,
        texture: (datum: Record<string, unknown>) =>
          isOpen(datum) ? 'bias-rl' : undefined,
        textureColor: colors.surface || undefined,
        textureSize: 6,
        texturePadding: 0,
      },
      state: {
        hover: { stroke: colors.text, lineWidth: 1 },
        ...look.focusStates('fill'),
      },
    },
    axes: [
      {
        orient: 'bottom',
        label: {
          style: { fontSize: 10 },
          autoHide: true,
          autoLimit: true,
        },
        tick: { visible: false },
      },
      {
        orient: 'left',
        label: {
          formatMethod: (val: number | string) => formatTokens(Number(val)),
          style: { fontSize: 10 },
        },
        grid: {
          visible: true,
          style: { lineDash: [3, 3] },
        },
      },
    ],
    tooltip: {
      // The breakdown of the period under the pointer, not one segment.
      mark: { visible: false },
      dimension: {
        title: {
          value: (datum: Record<string, unknown>) =>
            isOpen(datum)
              ? `${String(datum.label)} · ${t('still counting')}`
              : String(datum?.label ?? ''),
        },
        content: [
          {
            key: (datum: Record<string, unknown>) => String(datum?.model ?? ''),
            value: (datum: Record<string, unknown>) =>
              Number(datum?.tokens) || 0,
          },
        ],
        // Largest first with "Other" last, each row keeping its swatch.
        updateContent: (rows: TooltipRow[]) => {
          const value = (row: TooltipRow) => Number(row.value) || 0
          const models = rows
            .filter((row) => row.key !== otherLabel)
            .sort((a, b) => value(b) - value(a))
          const rest = [
            ...models.slice(TOOLTIP_MAX_ROWS),
            ...rows.filter((row) => row.key === otherLabel),
          ]
          const restSum = rest.reduce((sum, row) => sum + value(row), 0)
          const result: TooltipRow[] = models
            .slice(0, TOOLTIP_MAX_ROWS)
            .map((row) => ({ ...row, value: formatTokens(value(row)) }))
          if (models.length > TOOLTIP_MAX_ROWS) {
            result.push({
              key: t('+{{count}} more', { count: rest.length }),
              value: formatTokens(restSum),
            })
          } else if (rest.length > 0) {
            result.push({ ...rest[0], value: formatTokens(restSum) })
          }
          const total = rows.reduce((sum, row) => sum + value(row), 0)
          result.unshift({ key: t('Total:'), value: formatTokens(total) })
          return result
        },
      },
    },
    animationAppear: { duration: 500 },
  }
}
