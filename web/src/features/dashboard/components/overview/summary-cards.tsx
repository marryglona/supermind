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
import { ArrowUpRightIcon } from '@phosphor-icons/react'
import { useQuery } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import { CountUp } from '@/components/count-up'
import { StaggerContainer, StaggerItem } from '@/components/page-transition'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { getUserQuotaDates } from '@/features/dashboard/api'
import { useSummaryCardsConfig } from '@/features/dashboard/hooks/use-dashboard-config'
import type { QuotaDataItem } from '@/features/dashboard/types'
import { useStatus } from '@/hooks/use-status'
import { toIntlLocale } from '@/i18n/languages'
import { getSelf } from '@/lib/api'
import { getCurrencyLabel, isCurrencyDisplayEnabled } from '@/lib/currency'
import { formatNumber, formatQuota, formatUnitCount } from '@/lib/format'
import { requireServerSuccess } from '@/lib/server-error-message'
import { computeTimeRange } from '@/lib/time'
import { cn } from '@/lib/utils'
import { useAuthStore } from '@/stores/auth-store'

import { StatCard } from '../ui/stat-card'

const SUMMARY_SPARKLINE_BUCKETS = 12

type SummarySparklineKey = 'usage' | 'requests'

function getBucketIndex(
  timestamp: number,
  start: number,
  end: number,
  bucketCount: number
): number {
  if (end <= start) return 0
  const ratio = (timestamp - start) / (end - start)
  return Math.min(bucketCount - 1, Math.max(0, Math.floor(ratio * bucketCount)))
}

function buildSummarySparklines(
  data: QuotaDataItem[],
  start: number,
  end: number
): Record<SummarySparklineKey, number[]> {
  const usage = Array.from({ length: SUMMARY_SPARKLINE_BUCKETS }, () => 0)
  const requests = Array.from({ length: SUMMARY_SPARKLINE_BUCKETS }, () => 0)

  for (const item of data) {
    const timestamp = Number(item.created_at) || start
    const index = getBucketIndex(
      timestamp,
      start,
      end,
      SUMMARY_SPARKLINE_BUCKETS
    )
    usage[index] += Number(item.quota) || 0
    requests[index] += Number(item.count) || 0
  }

  return {
    usage,
    requests,
  }
}

function getSummarySparkline(
  key: string,
  sparklineData: Record<SummarySparklineKey, number[]>
): number[] | undefined {
  if (key === 'usage') return sparklineData.usage
  if (key === 'requests') return sparklineData.requests
  return undefined
}

function getRunwayDays(
  remainQuota: number,
  recentUsage: number
): number | null {
  if (remainQuota <= 0 || recentUsage <= 0) return null
  const days = remainQuota / recentUsage
  if (!Number.isFinite(days)) return null
  return days
}

type HealthLevel = 'healthy' | 'caution' | 'critical'

function getHealthLevel(remainQuota: number, recentUsage: number): HealthLevel {
  if (remainQuota <= 0) return 'critical'
  const days = getRunwayDays(remainQuota, recentUsage)
  if (days !== null && days < 3) return 'caution'
  return 'healthy'
}

const HEALTH_CONFIG: Record<
  HealthLevel,
  { dotClass: string; labelKey: string }
> = {
  healthy: {
    dotClass: 'bg-success',
    labelKey: 'Healthy',
  },
  caution: {
    dotClass: 'bg-warning',
    labelKey: 'Low balance',
  },
  critical: {
    dotClass: 'bg-destructive',
    labelKey: 'Balance depleted',
  },
}

export function SummaryCards() {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const user = useAuthStore((state) => state.auth.user)
  const { status, loading } = useStatus()

  const summaryTimeRange = useMemo(() => computeTimeRange(1), [])
  // The signed-in user in the store is a login snapshot; read fresh totals on every visit.
  const selfQuery = useQuery({
    queryKey: ['dashboard', 'overview', 'self', user?.id],
    queryFn: async () => requireServerSuccess(await getSelf()).data,
    staleTime: 0,
    enabled: Boolean(user),
  })
  const counters = selfQuery.data ?? user
  const remainQuota = Number(counters?.quota ?? 0)
  const usedQuota = Number(counters?.used_quota ?? 0)
  const requestCount = Number(counters?.request_count ?? 0)

  const usageTrendQuery = useQuery({
    queryKey: [
      'dashboard',
      'overview',
      'summary-sparklines',
      user?.id,
      summaryTimeRange.start_timestamp,
      summaryTimeRange.end_timestamp,
    ],
    queryFn: async () =>
      requireServerSuccess(
        await getUserQuotaDates({
          start_timestamp: summaryTimeRange.start_timestamp,
          end_timestamp: summaryTimeRange.end_timestamp,
          default_time: 'hour',
        })
      ),
    staleTime: 60 * 1000,
    enabled: Boolean(user),
  })

  const currencyEnabledFromStore = isCurrencyDisplayEnabled()
  const statusCurrencyFlag =
    typeof status?.display_in_currency === 'boolean'
      ? Boolean(status.display_in_currency)
      : undefined
  const currencyEnabled =
    statusCurrencyFlag !== undefined
      ? statusCurrencyFlag
      : currencyEnabledFromStore
  const currencyLabel = currencyEnabled ? getCurrencyLabel() : 'Tokens'

  const sparklineData = useMemo(
    () =>
      buildSummarySparklines(
        usageTrendQuery.data?.data ?? [],
        summaryTimeRange.start_timestamp,
        summaryTimeRange.end_timestamp
      ),
    [
      summaryTimeRange.end_timestamp,
      summaryTimeRange.start_timestamp,
      usageTrendQuery.data?.data,
    ]
  )

  const recentUsage = useMemo(
    () =>
      (usageTrendQuery.data?.data ?? []).reduce(
        (total, item) => total + (Number(item.quota) || 0),
        0
      ),
    [usageTrendQuery.data?.data]
  )

  const healthLevel = getHealthLevel(remainQuota, recentUsage)
  const healthCfg = HEALTH_CONFIG[healthLevel]
  const runwayDays = getRunwayDays(remainQuota, recentUsage)

  const hasRecentUsage = usageTrendQuery.isSuccess
  const hasBalance = user?.quota != null
  const hasHealth = hasBalance && (remainQuota <= 0 || hasRecentUsage)
  const todayUsageDisplay = hasRecentUsage ? (
    <CountUp value={recentUsage} format={formatQuota} />
  ) : (
    '—'
  )
  let runwayDisplay: string
  if (!hasHealth) {
    runwayDisplay = t('Unavailable')
  } else if (runwayDays !== null) {
    if (runwayDays < 1) {
      runwayDisplay = t('Less than 1 day left')
    } else if (runwayDays > 999) {
      runwayDisplay = `999+ ${t('days')}`
    } else {
      runwayDisplay = `~${formatUnitCount(Math.floor(runwayDays), 'day', locale)}`
    }
  } else if (remainQuota <= 0) {
    runwayDisplay = t('Balance depleted')
  } else {
    runwayDisplay = t('No recent usage')
  }

  const items = useSummaryCardsConfig({
    usedDisplay: <CountUp value={usedQuota} format={formatQuota} />,
    requestCountDisplay: (
      <CountUp
        value={requestCount}
        format={(count) => formatNumber(count, locale)}
      />
    ),
    todayUsageDisplay,
    currencyEnabled,
    currencyLabel,
  }).map((config, index) => {
    const tones = ['accent-1', 'accent-2', 'accent-3'] as const

    return {
      key: config.key,
      title: config.title,
      value: config.value,
      desc: config.description,
      icon: config.icon,
      tone: tones[index] ?? 'accent-3',
      sparkline:
        config.key === 'todayUsage'
          ? sparklineData.usage
          : getSummarySparkline(config.key, sparklineData),
      sparklineVariant: 'line' as const,
    }
  })

  return (
    <section className='bg-card corners rounded-lg border'>
      <div className='grid lg:grid-cols-[minmax(15rem,.42fr)_minmax(0,1fr)]'>
        <div className='flex min-w-0 flex-col justify-between gap-4 border-b p-5 sm:p-6 lg:border-r lg:border-b-0'>
          <div className='flex flex-wrap items-center justify-between gap-2'>
            <h2 className='text-subtle-foreground text-2xs font-mono font-medium tracking-[0.08em] uppercase'>
              {t('Credit remaining')}
            </h2>
            {hasHealth && (
              <span className='text-muted-foreground inline-flex items-center gap-1.5 text-xs'>
                <span
                  aria-hidden='true'
                  className={cn('size-1.5 rounded-full', healthCfg.dotClass)}
                />
                {t(healthCfg.labelKey)}
              </span>
            )}
          </div>
          <div>
            <div className='font-mono text-3xl font-semibold tracking-tight break-all tabular-nums sm:text-4xl'>
              {hasBalance ? (
                <CountUp value={remainQuota} format={formatQuota} />
              ) : (
                '—'
              )}
            </div>
            <div className='text-muted-foreground mt-2 flex items-center gap-2 text-xs'>
              {t('Runway')}
              <span aria-hidden='true'>/</span>
              {usageTrendQuery.isLoading ? (
                <span role='status' aria-label={t('Loading...')}>
                  <Skeleton className='h-3 w-16' />
                </span>
              ) : (
                <span>{runwayDisplay}</span>
              )}
            </div>
          </div>
          <Button
            size='sm'
            variant='outline'
            className='w-fit gap-3'
            render={<Link to='/wallet' />}
          >
            {t('Wallet')}
            <ArrowUpRightIcon aria-hidden='true' data-icon='inline-end' />
          </Button>
        </div>
        <div className='flex min-w-0 flex-col justify-between gap-4 p-4 sm:p-6'>
          <div className='flex flex-wrap items-start justify-between gap-3'>
            <div className='flex flex-col gap-1'>
              <h2 className='text-title font-mono font-medium'>
                {t('Usage at a glance')}
              </h2>
              <p className='text-muted-foreground text-ui'>
                {t('Monitor balance, usage, and request volume')}
              </p>
            </div>
          </div>
          <StaggerContainer className='grid grid-cols-1 divide-y sm:grid-cols-3 sm:divide-x sm:divide-y-0'>
            {items.map((it) => (
              <StaggerItem
                key={it.key}
                className='min-w-0 py-2.5 sm:px-3 sm:py-0 sm:first:pl-0 sm:last:pr-0'
              >
                <StatCard
                  title={it.title}
                  value={it.value}
                  description={it.desc}
                  icon={it.icon}
                  tone={it.tone}
                  sparkline={
                    hasRecentUsage && usageTrendQuery.data.data?.length
                      ? it.sparkline
                      : undefined
                  }
                  sparklineVariant={it.sparklineVariant}
                  loading={
                    loading ||
                    (it.key === 'todayUsage' && usageTrendQuery.isLoading)
                  }
                  error={
                    (it.key === 'todayUsage' && !hasRecentUsage) ||
                    (it.key === 'usage' && user?.used_quota == null) ||
                    (it.key === 'requests' && user?.request_count == null)
                  }
                  iconTone='neutral'
                  compactMobile
                />
              </StaggerItem>
            ))}
          </StaggerContainer>
        </div>
      </div>
    </section>
  )
}
