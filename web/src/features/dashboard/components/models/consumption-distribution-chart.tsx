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
import {
  ChartLineIcon,
  ChartBarIcon,
  CardholderIcon,
} from '@phosphor-icons/react'
import { VChart } from '@visactor/react-vchart'
import { useEffect, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { IconBadge } from '@/components/ui/icon-badge'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'
import {
  CONSUMPTION_DISTRIBUTION_CHART_OPTIONS,
  DEFAULT_TIME_GRANULARITY,
} from '@/features/dashboard/constants'
import { processChartData } from '@/features/dashboard/lib'
import type {
  ConsumptionDistributionChartType,
  QuotaDataItem,
} from '@/features/dashboard/types'
import { useThemeRadiusPx } from '@/lib/theme-radius'
import type { TimeGranularity } from '@/lib/time'
import { useChartTheme } from '@/lib/use-chart-theme'
import { VCHART_OPTION } from '@/lib/vchart'

import { ChartViewport } from '../ui/chart-viewport'

interface ConsumptionDistributionChartProps {
  data: QuotaDataItem[]
  loading?: boolean
  error?: boolean
  timeGranularity?: TimeGranularity
  defaultChartType?: ConsumptionDistributionChartType
}

const CHART_TYPE_ICONS: Record<
  ConsumptionDistributionChartType,
  typeof ChartBarIcon
> = {
  bar: ChartBarIcon,
  area: ChartLineIcon,
}

export function ConsumptionDistributionChart(
  props: ConsumptionDistributionChartProps
) {
  const { t } = useTranslation()
  const { resolvedTheme, themeName, themeReady, colors } = useChartTheme()
  const chartRadius = useThemeRadiusPx('--radius-md')
  const [chartType, setChartType] = useState<ConsumptionDistributionChartType>(
    props.defaultChartType ?? 'bar'
  )
  const timeGranularity = props.timeGranularity ?? DEFAULT_TIME_GRANULARITY

  useEffect(() => {
    if (props.defaultChartType) setChartType(props.defaultChartType)
  }, [props.defaultChartType])

  const chartData = useMemo(
    () =>
      processChartData(
        props.loading ? [] : props.data,
        timeGranularity,
        t,
        chartRadius,
        colors
      ),
    [props.data, props.loading, timeGranularity, t, chartRadius, colors]
  )
  const spec = chartType === 'bar' ? chartData.spec_line : chartData.spec_area
  const specType = typeof spec?.type === 'string' ? spec.type : chartType
  const chartKey = [
    chartType,
    specType,
    props.loading ? 'loading' : 'ready',
    props.data.length,
    resolvedTheme,
  ].join('-')

  return (
    <section className='bg-card min-w-0 overflow-hidden rounded-lg border'>
      <header className='flex flex-wrap items-center justify-between gap-3 border-b p-4 sm:px-5'>
        <div className='flex items-center gap-2'>
          <IconBadge tone='neutral' size='sm'>
            <CardholderIcon />
          </IconBadge>
          <div>
            <h3 className='text-ui font-mono font-semibold'>
              {t('Quota Distribution')}
            </h3>
            {!props.loading && !props.error && (
              <span className='text-muted-foreground font-mono text-xs tabular-nums'>
                {t('Total:')} {chartData.totalQuotaDisplay}
              </span>
            )}
          </div>
        </div>

        <Tabs
          className='max-w-full'
          value={chartType}
          onValueChange={(value) =>
            setChartType(value as ConsumptionDistributionChartType)
          }
        >
          <TabsList
            aria-label={t('Quota Distribution')}
            className='max-w-full flex-wrap group-data-horizontal/tabs:h-auto'
          >
            {CONSUMPTION_DISTRIBUTION_CHART_OPTIONS.map((item) => {
              const Icon = CHART_TYPE_ICONS[item.value]
              return (
                <TabsTrigger
                  key={item.value}
                  value={item.value}
                  className='min-h-8 px-2.5 text-xs'
                >
                  <Icon aria-hidden='true' className='size-3.5' />
                  {t(item.labelKey)}
                </TabsTrigger>
              )
            })}
          </TabsList>
        </Tabs>
      </header>

      <ChartViewport
        label={t('Quota Distribution')}
        loading={Boolean(props.loading || !themeReady)}
        error={props.error}
        empty={!props.data.length}
      >
        {themeReady && spec && (
          <VChart
            key={chartKey}
            spec={{
              ...spec,
              theme: themeName,
              background: 'transparent',
            }}
            option={VCHART_OPTION}
          />
        )}
      </ChartViewport>
    </section>
  )
}
