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
import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { CountUp } from '@/components/count-up'
import { Skeleton } from '@/components/ui/skeleton'
import {
  type OverviewPeriod,
  type OverviewWindow,
  relativeChange,
  runwayDays,
  sumUsage,
  type UsageTotals,
} from '@/features/dashboard/lib/overview'
import type { QuotaDataItem } from '@/features/dashboard/types'
import { useSelfQuery } from '@/hooks/use-self-query'
import { toIntlLocale } from '@/i18n/languages'
import {
  formatCompactNumber,
  formatNumber,
  formatQuota,
  formatUnitCount,
} from '@/lib/format'
import { cn } from '@/lib/utils'
import { useAuthStore } from '@/stores/auth-store'

const CHANGE_KEYS: Record<OverviewPeriod, string> = {
  '24h': '{{change}} vs previous 24 hours',
  '7d': '{{change}} vs previous 7 days',
  '30d': '{{change}} vs previous 30 days',
}

// Below this many days left the runway reads as a warning.
const LOW_RUNWAY_DAYS = 3
const LONG_RUNWAY_DAYS = 365

function Kpi(props: {
  label: string
  value: ReactNode
  detail: ReactNode
  valueLoading: boolean
  detailLoading: boolean
  detailClassName?: string
}) {
  return (
    <div className='bg-card flex min-w-0 flex-col gap-1 p-4 sm:px-5'>
      <dt className='text-muted-foreground text-2xs font-medium tracking-wide uppercase sm:text-xs sm:tracking-wider'>
        {props.label}
      </dt>
      <dd className='h-7 truncate font-mono text-xl leading-7 font-semibold tracking-tight tabular-nums sm:h-8 sm:text-2xl sm:leading-8'>
        {props.valueLoading ? (
          <Skeleton className='mt-1 h-5 w-20 sm:h-6 sm:w-24' />
        ) : (
          props.value
        )}
      </dd>
      <dd
        className={cn(
          'text-muted-foreground min-h-8 text-xs sm:min-h-4',
          props.detailClassName
        )}
      >
        {props.detailLoading ? (
          <Skeleton className='mt-0.5 h-3 w-28' />
        ) : (
          props.detail
        )}
      </dd>
    </div>
  )
}

function Unavailable() {
  const { t } = useTranslation()
  return (
    <>
      <span aria-hidden='true'>—</span>
      <span className='sr-only'>{t('Unavailable')}</span>
    </>
  )
}

/**
 * The four figures the overview opens with: the balance and how long it
 * lasts, then the period's spend, requests and tokens with their change
 * against the same length of time before.
 */
export function OverviewKpis(props: {
  period: OverviewPeriod
  window: OverviewWindow
  usage: UseQueryResult<QuotaDataItem[]>
  previousUsage: UseQueryResult<QuotaDataItem[]>
  /** Usage statistics are switched off on the server. */
  statsOff: boolean
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const signInUser = useAuthStore((state) => state.auth.user)
  // Read a fresh balance on every visit; the sidebar balance shares this
  // entry. The sign-in snapshot stands in only when the read fails.
  const selfQuery = useSelfQuery({ staleTime: 0 })
  const balance = Number(
    selfQuery.data?.quota ??
      (selfQuery.isError ? signInUser?.quota : Number.NaN)
  )
  const hasBalance = Number.isFinite(balance)
  // Nothing spent and nothing left: the balance was never funded, which is
  // the start of an account rather than an alarm.
  const neverFunded =
    Number(
      selfQuery.data?.used_quota ??
        (selfQuery.isError ? signInUser?.used_quota : Number.NaN)
    ) === 0

  const current = props.usage.data ? sumUsage(props.usage.data) : undefined
  const previous = props.previousUsage.data
    ? sumUsage(props.previousUsage.data)
    : undefined
  const usageLoading = !props.statsOff && props.usage.isPending
  const usageFailed = !props.statsOff && props.usage.isError
  const changeLoading =
    usageLoading || (!props.statsOff && props.previousUsage.isPending)
  const percent = new Intl.NumberFormat(locale, {
    style: 'percent',
    maximumFractionDigits: 0,
    signDisplay: 'exceptZero',
  })

  const changeDetail = (pick: (totals: UsageTotals) => number) => {
    if (props.statsOff) return t('Usage statistics are off')
    if (usageFailed) return t('Failed to load')
    if (!current || !previous) {
      return props.previousUsage.isError ? t('Change unavailable') : null
    }
    const change = relativeChange(pick(current), pick(previous))
    // Nothing before to compare with: no change to state.
    if (change === null) return null
    return t(CHANGE_KEYS[props.period], { change: percent.format(change) })
  }
  const usageValue = (
    value: number | undefined,
    format: (n: number) => string
  ) =>
    props.statsOff || usageFailed || value === undefined ? (
      <Unavailable />
    ) : (
      <CountUp value={value} format={format} />
    )

  const runway = current
    ? runwayDays(balance, current.quota, props.window.days)
    : null
  // Without a balance (it shows as unavailable) there is no runway to state.
  let runwayText: ReactNode = null
  let runwayTone: string | undefined
  if (!hasBalance) {
    runwayText = null
  } else if (balance <= 0 && neverFunded) {
    runwayText = t('Not topped up yet')
  } else if (balance <= 0) {
    runwayText = t('Balance depleted')
    runwayTone = 'text-destructive'
  } else if (props.statsOff || !current) {
    runwayText = t('No usage data')
  } else if (runway === null) {
    runwayText = t('No spend in this period')
  } else if (runway < 1) {
    runwayText = t('Less than 1 day left')
    runwayTone = 'text-warning-text'
  } else if (runway > LONG_RUNWAY_DAYS) {
    runwayText = t('Enough for over a year')
  } else {
    runwayText = t('Enough for about {{duration}}', {
      duration: formatUnitCount(Math.floor(runway), 'day', locale),
    })
    if (runway < LOW_RUNWAY_DAYS) runwayTone = 'text-warning-text'
  }

  return (
    <section className='bg-border corners rounded-lg border'>
      <dl
        aria-busy={usageLoading}
        className='grid grid-cols-2 gap-px overflow-hidden rounded-[calc(var(--radius-lg)-1px)] lg:grid-cols-4'
      >
        <Kpi
          label={t('Balance')}
          value={
            hasBalance ? (
              <CountUp value={balance} format={formatQuota} />
            ) : (
              <Unavailable />
            )
          }
          detail={runwayText}
          detailClassName={runwayTone}
          valueLoading={selfQuery.isPending}
          detailLoading={selfQuery.isPending || usageLoading}
        />
        <Kpi
          label={t('Spend')}
          value={usageValue(current?.quota, formatQuota)}
          detail={changeDetail((totals) => totals.quota)}
          valueLoading={usageLoading}
          detailLoading={changeLoading}
        />
        <Kpi
          label={t('Requests')}
          value={usageValue(current?.count, (count) =>
            formatNumber(count, locale)
          )}
          detail={changeDetail((totals) => totals.count)}
          valueLoading={usageLoading}
          detailLoading={changeLoading}
        />
        <Kpi
          label={t('Tokens')}
          value={usageValue(current?.tokens, (tokens) =>
            formatCompactNumber(tokens, locale)
          )}
          detail={changeDetail((totals) => totals.tokens)}
          valueLoading={usageLoading}
          detailLoading={changeLoading}
        />
      </dl>
    </section>
  )
}
