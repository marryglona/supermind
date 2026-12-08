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
  HashIcon,
  CoinsIcon,
  StackIcon,
  DownloadSimpleIcon,
  UploadSimpleIcon,
  GaugeIcon,
  LightningIcon,
  FlameIcon,
  TrendUpIcon,
  PulseIcon,
  type Icon as PhosphorIcon,
} from '@phosphor-icons/react'
import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import type { IconBadgeTone } from '@/components/ui/icon-badge'
import { safeDivide } from '@/features/dashboard/lib'

interface StatCardConfig {
  key: string
  title: string
  description: string
  icon: PhosphorIcon
  iconTone: IconBadgeTone
  getValue: (stat: Record<string, number>, days?: number) => number
}

/**
 * A metric on the call analytics tab. The caption names the metric whole;
 * a description appears only where it adds what the caption cannot say.
 */
type ModelStatCardConfig = Omit<StatCardConfig, 'description'> & {
  description?: string
}

export function useModelStatCardsConfig(): ModelStatCardConfig[] {
  const { t } = useTranslation()

  return [
    {
      key: 'count',
      title: t('Requests'),
      icon: HashIcon,
      iconTone: 'info',
      getValue: (stat) => stat?.rpm ?? 0,
    },
    {
      key: 'quota',
      title: t('Spend'),
      icon: CoinsIcon,
      iconTone: 'success',
      getValue: (stat) => stat?.quota ?? 0,
    },
    {
      key: 'tokens',
      title: t('Tokens'),
      icon: StackIcon,
      iconTone: 'chart-8',
      getValue: (stat) => stat?.tpm ?? 0,
    },
    {
      key: 'cacheRead',
      title: t('Cache Read'),
      icon: DownloadSimpleIcon,
      iconTone: 'chart-2',
      getValue: (stat) => stat?.cacheRead ?? 0,
    },
    {
      key: 'cacheCreation',
      title: t('Cache Write'),
      icon: UploadSimpleIcon,
      iconTone: 'chart-4',
      getValue: (stat) => stat?.cacheCreation ?? 0,
    },
    {
      key: 'avgRpm',
      title: t('Requests per minute'),
      description: t('Average for the period'),
      icon: GaugeIcon,
      iconTone: 'chart-3',
      getValue: (stat, timeRangeMinutes = 1) =>
        safeDivide(stat?.rpm ?? 0, timeRangeMinutes),
    },
    {
      key: 'avgTpm',
      title: t('Tokens per minute'),
      description: t('Average for the period'),
      icon: LightningIcon,
      iconTone: 'warning',
      getValue: (stat, timeRangeMinutes = 1) =>
        safeDivide(stat?.tpm ?? 0, timeRangeMinutes),
    },
  ]
}

export function useSummaryCardsConfig(totals: {
  todayUsageDisplay: ReactNode
  usedDisplay: ReactNode
  requestCountDisplay: ReactNode
  currencyLabel: string
  currencyEnabled: boolean
}) {
  const { t } = useTranslation()

  return [
    {
      key: 'todayUsage',
      title: t('Last 24h usage'),
      value: totals.todayUsageDisplay,
      description: totals.currencyEnabled
        ? `${t('Consumed in the last 24 hours')} (${totals.currencyLabel})`
        : t('Consumed in the last 24 hours'),
      icon: FlameIcon,
    },
    {
      key: 'usage',
      title: t('Historical Usage'),
      value: totals.usedDisplay,
      description: totals.currencyEnabled
        ? `${t('Total consumed')} (${totals.currencyLabel})`
        : t('Total consumed quota'),
      icon: TrendUpIcon,
    },
    {
      key: 'requests',
      title: t('Request Count'),
      value: totals.requestCountDisplay,
      description: t('Total requests made'),
      icon: PulseIcon,
    },
  ]
}
