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
import { ArrowRightIcon } from '@phosphor-icons/react'
import type { UseQueryResult } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import { useId } from 'react'
import { useTranslation } from 'react-i18next'

import { EmptyState } from '@/components/empty-state'
import { ErrorState } from '@/components/error-state'
import { buttonVariants } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { RECENT_REQUEST_COUNT } from '@/features/dashboard/lib/overview-queries'
import { ModelBadge } from '@/features/usage-logs/components/model-badge'
import type { UsageLog } from '@/features/usage-logs/data/schema'
import { toIntlLocale } from '@/i18n/languages'
import {
  formatLogQuota,
  formatNumber,
  formatTimestampRelative,
  formatTimestampToDate,
} from '@/lib/format'
import { cn } from '@/lib/utils'

const ROW_CLASS =
  'grid h-10 grid-cols-[minmax(0,1fr)_5.5rem] items-center gap-3 px-4 text-xs sm:grid-cols-[6.5rem_minmax(0,1fr)_5.5rem] sm:px-5 md:grid-cols-[7.5rem_minmax(0,1.4fr)_minmax(0,0.8fr)_minmax(0,1fr)_5.5rem]'

/** The latest requests the signed-in user made, with a way to the full log. */
export function RecentRequestsPanel(props: {
  className?: string
  query: UseQueryResult<UsageLog[]>
}) {
  const { t, i18n } = useTranslation()
  const headingId = useId()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const logs = props.query.data ?? []

  let body
  if (props.query.isPending) {
    body = (
      <ul role='status' aria-label={t('Loading...')} className='divide-y'>
        {Array.from({ length: RECENT_REQUEST_COUNT }, (_, index) => (
          <li key={index} className={ROW_CLASS}>
            <Skeleton className='hidden h-3 w-20 sm:block' />
            <Skeleton className='h-5 w-40 max-w-full' />
            <Skeleton className='hidden h-3 w-16 md:block' />
            <Skeleton className='hidden h-3 w-24 md:block' />
            <Skeleton className='h-3 w-14' />
          </li>
        ))}
      </ul>
    )
  } else if (props.query.isError) {
    body = (
      <div role='alert' className='flex flex-1 flex-col justify-center'>
        <ErrorState className='min-h-36' title={t('Failed to load')} />
      </div>
    )
  } else if (logs.length === 0) {
    body = (
      <div className='flex flex-1 flex-col justify-center'>
        <EmptyState compact title={t('No requests yet')} />
      </div>
    )
  } else {
    body = (
      <ol className='divide-y'>
        {logs.map((log) => (
          <li key={log.id} className={ROW_CLASS}>
            <time
              dateTime={new Date(log.created_at * 1000).toISOString()}
              title={formatTimestampToDate(log.created_at)}
              className='text-subtle-foreground hidden truncate sm:block'
            >
              {formatTimestampRelative(log.created_at, 'seconds', locale)}
            </time>
            <span className='flex min-w-0'>
              <ModelBadge modelName={log.model_name} className='max-w-full' />
            </span>
            <span className='text-muted-foreground hidden truncate md:block'>
              {log.token_name}
            </span>
            <span className='text-muted-foreground hidden truncate font-mono tabular-nums md:block'>
              {formatNumber(log.prompt_tokens, locale)} →{' '}
              {formatNumber(log.completion_tokens, locale)}
            </span>
            <span className='text-right font-mono tabular-nums'>
              {formatLogQuota(log.quota)}
            </span>
          </li>
        ))}
      </ol>
    )
  }

  return (
    <section
      aria-labelledby={headingId}
      className={cn(
        'bg-card flex min-w-0 flex-col overflow-hidden rounded-lg border',
        props.className
      )}
    >
      <header className='flex min-h-12 items-center gap-3 border-b px-4 py-2.5 sm:px-5'>
        <h2 id={headingId} className='text-ui font-semibold'>
          {t('Recent requests')}
        </h2>
        <Link
          to='/usage-logs/$section'
          params={{ section: 'common' }}
          className={cn(
            buttonVariants({
              variant: 'link',
              size: 'sm',
              className: 'ml-auto px-0 has-data-[icon=inline-end]:pr-0',
            })
          )}
        >
          {t('All usage logs')}
          <ArrowRightIcon aria-hidden='true' data-icon='inline-end' />
        </Link>
      </header>
      {body}
    </section>
  )
}
