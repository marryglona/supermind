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
import { useTranslation } from 'react-i18next'

import { Skeleton } from '@/components/ui/skeleton'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber, formatQuota } from '@/lib/format'

import type { UserWalletData } from '../types'

const statsGrid =
  'grid grid-cols-2 gap-px overflow-hidden rounded-lg border bg-border sm:grid-cols-3'
const statCell = 'min-w-0 bg-card px-4 py-4 sm:px-5'
const balanceCell = 'col-span-2 sm:col-span-1'

interface WalletStatsCardProps {
  user: UserWalletData | null
  loading?: boolean
}

export function WalletStatsCard(props: WalletStatsCardProps) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  if (props.loading) {
    return (
      <div className={statsGrid} aria-busy='true'>
        {['balance', 'usage', 'requests'].map((key) => (
          <div
            key={key}
            className={`${statCell} ${key === 'balance' ? balanceCell : ''}`}
          >
            <Skeleton className='h-3.5 w-full' />
            <Skeleton className='mt-2 h-6 w-full sm:h-7' />
            <Skeleton className='mt-1.5 hidden h-3.5 w-24 md:block' />
          </div>
        ))}
      </div>
    )
  }

  const stats: {
    label: string
    value: string
    description: string
    primary?: boolean
  }[] = [
    {
      label: t('Current Balance'),
      value: formatQuota(props.user?.quota ?? 0),
      description: t('Remaining quota'),
      primary: true,
    },
    {
      label: t('Total Usage'),
      value: formatQuota(props.user?.used_quota ?? 0),
      description: t('Total consumed quota'),
    },
    {
      label: t('API Requests'),
      value: formatNumber(props.user?.request_count ?? 0, locale),
      description: t('Total requests made'),
    },
  ]

  return (
    <dl className={statsGrid}>
      {stats.map((item) => (
        <div
          key={item.label}
          className={`${statCell} ${item.primary ? balanceCell : ''}`}
        >
          <dt className='text-subtle-foreground text-2xs font-mono font-medium tracking-[0.08em] uppercase'>
            {item.label}
          </dt>

          <dd className='mt-2 font-mono text-xl font-semibold tracking-tight break-all tabular-nums sm:text-2xl'>
            {item.value}
            <span className='text-muted-foreground mt-1 hidden font-sans text-xs font-normal tracking-normal md:block'>
              {item.description}
            </span>
          </dd>
        </div>
      ))}
    </dl>
  )
}
