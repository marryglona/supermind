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
import { ChartNoAxesCombined } from 'lucide-react'
import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { EmptyState } from '@/components/empty-state'
import { ErrorState } from '@/components/error-state'
import { LoadingState } from '@/components/loading-state'
import { cn } from '@/lib/utils'

export function ChartViewport(props: {
  label: string
  loading: boolean
  empty: boolean
  error?: boolean
  emptyMessage?: string
  children: ReactNode
  className?: string
}) {
  const { t } = useTranslation()
  let content = props.children
  if (props.error) {
    content = (
      <div role='alert'>
        <ErrorState className='min-h-36' title={t('Failed to load')} />
      </div>
    )
  } else if (props.loading) {
    content = (
      <div role='status'>
        <LoadingState className='min-h-36' />
      </div>
    )
  } else if (props.empty) {
    content = (
      <div role='status'>
        <EmptyState
          icon={ChartNoAxesCombined}
          className='min-h-36'
          title={props.emptyMessage ?? t('No data available')}
        />
      </div>
    )
  }
  const showChart = !props.loading && !props.empty && !props.error
  return (
    <div
      role='group'
      aria-label={props.label}
      className={cn(
        'min-w-0 bg-background/30',
        showChart && 'h-72 p-2 sm:h-96 sm:p-4',
        showChart && props.className
      )}
    >
      {content}
    </div>
  )
}
