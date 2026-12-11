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
import type { UseQueryResult } from '@tanstack/react-query'
import { useId, useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import { EmptyState } from '@/components/empty-state'
import { ErrorState } from '@/components/error-state'
import { Progress } from '@/components/ui/progress'
import { Skeleton } from '@/components/ui/skeleton'
import { renderQuotaCompat } from '@/features/dashboard/lib/charts'
import { rankModelSpend } from '@/features/dashboard/lib/overview'
import type { QuotaDataItem } from '@/features/dashboard/types'
import { toIntlLocale } from '@/i18n/languages'
import {
  accentSeriesColors,
  useChartTheme,
  withAlpha,
} from '@/lib/use-chart-theme'

const LEADING_MODELS = 5
// The strength of the neutral the charts give "Other".
const REST_ALPHA = 0.14

/**
 * The models that spent the most in the period, each with its part of the
 * spend. A bar takes the colour its model has in the spend chart.
 */
export function ModelSpendPanel(props: {
  usage: UseQueryResult<QuotaDataItem[]>
  statsOff: boolean
}) {
  const { t, i18n } = useTranslation()
  const headingId = useId()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const { colors } = useChartTheme()
  const rows = props.usage.data
  const ranking = useMemo(
    () => rankModelSpend(rows ?? [], LEADING_MODELS),
    [rows]
  )
  const percent = new Intl.NumberFormat(locale, {
    style: 'percent',
    maximumFractionDigits: 0,
  })
  const barColors = accentSeriesColors(
    colors.series[0] ?? '',
    colors.neutral,
    ranking.leaders.length
  )
  const entries = ranking.leaders.map((leader, index) => ({
    key: leader.model,
    label: leader.model,
    mono: true,
    quota: leader.quota,
    share: leader.share,
    color: barColors[index],
  }))
  if (ranking.rest) {
    entries.push({
      key: '',
      label: t('Other'),
      mono: false,
      quota: ranking.rest.quota,
      share: ranking.rest.share,
      color: colors.neutral ? withAlpha(colors.neutral, REST_ALPHA) : '',
    })
  }

  let body
  if (props.statsOff) {
    body = (
      <div className='flex flex-1 flex-col justify-center'>
        <EmptyState compact title={t('Usage statistics are off')} />
      </div>
    )
  } else if (props.usage.isPending) {
    body = (
      <ul
        role='status'
        aria-label={t('Loading...')}
        className='flex flex-col gap-3'
      >
        {Array.from({ length: LEADING_MODELS }, (_, index) => (
          <li key={index} className='flex flex-col gap-2'>
            <Skeleton className='h-3.5 w-3/5' />
            <Skeleton className='h-1 w-full' />
          </li>
        ))}
      </ul>
    )
  } else if (props.usage.isError) {
    body = (
      <div role='alert' className='flex flex-1 flex-col justify-center'>
        <ErrorState className='min-h-36' title={t('Failed to load')} />
      </div>
    )
  } else if (entries.length === 0) {
    body = (
      <div className='flex flex-1 flex-col justify-center'>
        <EmptyState compact title={t('No spend in this period')} />
      </div>
    )
  } else {
    body = (
      <ol className='flex flex-col gap-3'>
        {entries.map((entry) => (
          <li key={entry.key} className='flex flex-col gap-1.5'>
            <div className='flex items-baseline justify-between gap-3 text-xs'>
              <span
                className={
                  entry.mono ? 'min-w-0 truncate font-mono' : 'min-w-0 truncate'
                }
              >
                {entry.label}
              </span>
              <span className='text-muted-foreground shrink-0 font-mono tabular-nums'>
                {renderQuotaCompat(entry.quota, 2)} ·{' '}
                {percent.format(entry.share)}
              </span>
            </div>
            <Progress
              aria-hidden='true'
              value={entry.share * 100}
              className='[&_[data-slot=progress-indicator]]:bg-current'
              style={{ color: entry.color }}
            />
          </li>
        ))}
      </ol>
    )
  }

  return (
    <section
      aria-labelledby={headingId}
      className='bg-card flex min-w-0 flex-col overflow-hidden rounded-lg border'
    >
      <header className='flex min-h-12 items-center gap-3 border-b px-4 py-2.5 sm:px-5'>
        <h2 id={headingId} className='text-ui font-semibold'>
          {t('Models')}
        </h2>
        <span className='text-muted-foreground ml-auto text-xs'>
          {t('Share of spend')}
        </span>
      </header>
      <div className='flex flex-1 flex-col p-4 sm:px-5'>{body}</div>
    </section>
  )
}
