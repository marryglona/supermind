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
  ChartPieIcon as PieChartIcon,
  ChartPieSliceIcon,
  RankingIcon,
  TrendUpIcon,
} from '@phosphor-icons/react'
import { useEffect, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { IconBadge } from '@/components/ui/icon-badge'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'
import {
  DEFAULT_TIME_GRANULARITY,
  MODEL_ANALYTICS_CHART_OPTIONS,
} from '@/features/dashboard/constants'
import { processChartData } from '@/features/dashboard/lib'
import type {
  ModelAnalyticsChartTab,
  QuotaDataItem,
} from '@/features/dashboard/types'
import { useThemeRadiusPx } from '@/lib/theme-radius'
import type { TimeGranularity } from '@/lib/time'
import { useChartTheme } from '@/lib/use-chart-theme'
import { VChart } from '@/lib/vchart'

import { ChartViewport } from '../ui/chart-viewport'

type ChartSpecKey = 'spec_model_line' | 'spec_pie' | 'spec_rank_bar'

const CHART_SPEC_KEYS: Record<ModelAnalyticsChartTab, ChartSpecKey> = {
  trend: 'spec_model_line',
  proportion: 'spec_pie',
  top: 'spec_rank_bar',
}

const CHART_TAB_ICONS: Record<ModelAnalyticsChartTab, typeof TrendUpIcon> = {
  trend: TrendUpIcon,
  proportion: ChartPieSliceIcon,
  top: RankingIcon,
}

interface ModelChartsProps {
  data: QuotaDataItem[]
  loading?: boolean
  error?: boolean
  timeGranularity?: TimeGranularity
  defaultChartTab?: ModelAnalyticsChartTab
}

export function ModelCharts(props: ModelChartsProps) {
  const { t } = useTranslation()
  const { resolvedTheme, themeName, themeReady, colors } = useChartTheme()
  const chartRadius = useThemeRadiusPx('--radius-md')
  const [activeTab, setActiveTab] = useState<ModelAnalyticsChartTab>(
    props.defaultChartTab ?? 'trend'
  )
  const timeGranularity = props.timeGranularity ?? DEFAULT_TIME_GRANULARITY

  useEffect(() => {
    if (props.defaultChartTab) setActiveTab(props.defaultChartTab)
  }, [props.defaultChartTab])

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

  const spec = chartData[CHART_SPEC_KEYS[activeTab]]
  const specType = typeof spec?.type === 'string' ? spec.type : activeTab
  const chartKey = [
    activeTab,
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
            <PieChartIcon />
          </IconBadge>
          <div>
            <h3 className='text-ui font-semibold'>
              {t('Model Call Analytics')}
            </h3>
            {!props.loading && !props.error && (
              <span className='text-muted-foreground font-mono text-xs tabular-nums'>
                {t('Total:')} {chartData.totalCountDisplay}
              </span>
            )}
          </div>
        </div>

        <Tabs
          value={activeTab}
          onValueChange={(value) =>
            setActiveTab(value as ModelAnalyticsChartTab)
          }
          className='max-w-full'
        >
          <TabsList
            aria-label={t('Model Call Analytics')}
            className='max-w-full flex-wrap group-data-horizontal/tabs:h-auto'
          >
            {MODEL_ANALYTICS_CHART_OPTIONS.map((tab) => {
              const Icon = CHART_TAB_ICONS[tab.value]
              return (
                <TabsTrigger
                  key={tab.value}
                  value={tab.value}
                  className='min-h-8 px-2.5 text-xs'
                >
                  <Icon aria-hidden='true' className='size-3.5' />
                  {t(tab.labelKey)}
                </TabsTrigger>
              )
            })}
          </TabsList>
        </Tabs>
      </header>

      <ChartViewport
        label={t('Model Call Analytics')}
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
          />
        )}
      </ChartViewport>
    </section>
  )
}
