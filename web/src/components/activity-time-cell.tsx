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

import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from '@/components/ui/tooltip'
import { toIntlLocale } from '@/i18n/languages'
import {
  formatTimestampRelative,
  formatTimestampToDate,
  isJustNow,
} from '@/lib/format'
import { cn } from '@/lib/utils'

interface TimestampCellProps {
  timestamp: number
  now?: number
  format?: 'relative' | 'absolute'
  locale?: string
  justNowLabel: string
  className?: string
}

export function TimestampCell(props: TimestampCellProps) {
  if (!props.timestamp || props.timestamp === -1) {
    return <span className='text-muted-foreground'>-</span>
  }

  const timestampMs = props.timestamp * 1000
  const absoluteTime = formatTimestampToDate(props.timestamp)
  if (props.format === 'absolute') {
    return (
      <time
        dateTime={new Date(timestampMs).toISOString()}
        className={cn('block whitespace-nowrap tabular-nums', props.className)}
      >
        {absoluteTime}
      </time>
    )
  }

  const now = props.now ?? Date.now()
  const relativeTime = isJustNow(timestampMs, now)
    ? props.justNowLabel
    : formatTimestampRelative(
        props.timestamp,
        'seconds',
        props.locale,
        'long',
        now
      )
  const [relativePrefix, relativeNumber, relativeSuffix] = relativeTime.split(
    /(\p{Number}+(?:[.,\u00a0\u202f]\p{Number}+)*)/u
  )

  return (
    <Tooltip>
      <TooltipTrigger
        render={
          <time
            dateTime={new Date(timestampMs).toISOString()}
            tabIndex={0}
            className={cn('block truncate', props.className)}
          />
        }
      >
        {relativePrefix}
        {relativeNumber && (
          <span className='tabular-nums'>{relativeNumber}</span>
        )}
        {relativeSuffix}
        {/* The tooltip is visual only; a screen reader gets the date here. */}
        <span className='sr-only'>, {absoluteTime}</span>
      </TooltipTrigger>
      <TooltipContent>
        <span className='tabular-nums'>{absoluteTime}</span>
      </TooltipContent>
    </Tooltip>
  )
}

export function ActivityTimeCell(props: {
  createdAt: number
  lastAt: number
  lastLabel: string
  lastClassName?: string
  now?: number
  format?: 'relative' | 'absolute'
  layout?: 'rows' | 'columns'
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)

  return (
    <div
      data-table-text='secondary'
      className={cn(
        'grid min-w-0 gap-y-1 text-xs font-normal',
        props.layout === 'columns'
          ? 'grid-flow-col grid-cols-2 grid-rows-[auto_1fr] items-start gap-x-3'
          : 'grid-cols-[auto_minmax(0,1fr)] items-center gap-x-2 in-data-[slot=table-cell]:grid-cols-[auto_max-content]',
        // In a table cell the times are shown whole: the column takes their
        // width rather than cut «7 дней назад» to «7 …».
        // Stacked relative times are focusable targets under 24 px high. WCAG
        // 2.5.8 wants their centres 24 px apart: one line (16 to 19 px) plus
        // 8 px keeps that; the 4 px gap left them 1 to 4 px short.
        props.layout !== 'columns' && props.format !== 'absolute' && 'gap-y-2'
      )}
    >
      <span className='text-muted-foreground'>{t('Created')}</span>
      <TimestampCell
        timestamp={props.createdAt}
        now={props.now}
        format={props.format}
        locale={locale}
        justNowLabel={t('Just now')}
        className={cn(
          'text-muted-foreground',
          props.layout === 'columns' && 'whitespace-normal'
        )}
      />
      <span className='text-muted-foreground'>{props.lastLabel}</span>
      <TimestampCell
        timestamp={props.lastAt}
        now={props.now}
        format={props.format}
        locale={locale}
        justNowLabel={t('Just now')}
        className={cn(
          props.lastClassName ?? 'text-muted-foreground',
          props.layout === 'columns' && 'whitespace-normal'
        )}
      />
    </div>
  )
}
