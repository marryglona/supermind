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
import { useQuery } from '@tanstack/react-query'
import { Activity, RotateCw } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { IconBadge } from '@/components/ui/icon-badge'
import { ScrollArea } from '@/components/ui/scroll-area'
import { getUptimeStatus } from '@/features/dashboard/api'
import type { UptimeMonitor } from '@/features/dashboard/types'
import { requireServerSuccess } from '@/lib/server-error-message'
import { cn } from '@/lib/utils'

import { PanelWrapper } from '../ui/panel-wrapper'

const MONITOR_STATES: Record<number, { label: string; dot: string }> = {
  0: { label: 'Unavailable', dot: 'bg-destructive' },
  1: { label: 'Online', dot: 'bg-success' },
  2: { label: 'Pending', dot: 'bg-warning' },
  3: { label: 'Maintenance', dot: 'bg-info' },
}

function MonitorState(props: { status: number }) {
  const { t } = useTranslation()
  const state = MONITOR_STATES[props.status]
  return (
    <span className='inline-flex items-center gap-1.5'>
      <span
        aria-hidden='true'
        className={cn(
          'size-1.5 rounded-full',
          state?.dot ?? 'bg-muted-foreground'
        )}
      />
      {t(state?.label ?? 'Unknown')}
    </span>
  )
}

export function UptimePanel() {
  const { t } = useTranslation()
  const query = useQuery({
    queryKey: ['dashboard', 'uptime'],
    queryFn: async () => requireServerSuccess(await getUptimeStatus()).data,
    staleTime: 60_000,
    retry: false,
    meta: { redirectOn500: false },
  })
  const groups = query.data ?? []

  return (
    <PanelWrapper
      title={
        <span className='flex items-center gap-2'>
          <IconBadge tone='neutral' size='sm'>
            <Activity />
          </IconBadge>
          {t('Uptime')}
        </span>
      }
      description={t('Grouped monitor status from Uptime Kuma')}
      loading={query.isPending}
      error={query.isError}
      empty={!groups.length}
      emptyMessage={t('No uptime monitoring configured')}
      height='h-80'
      contentClassName='p-0'
      headerActions={
        <Button
          variant='ghost'
          size='sm'
          onClick={() => void query.refetch()}
          aria-label={t('Refresh')}
          disabled={query.isFetching}
          className='size-9 p-0'
        >
          <RotateCw
            className={cn('size-3.5', query.isFetching && 'animate-spin')}
            aria-hidden='true'
          />
        </Button>
      }
    >
      <ScrollArea className='h-80'>
        <div>
          {groups.map((group, groupIdx) => (
            <div key={group.categoryName}>
              <div className='bg-muted/30 border-border/60 border-b px-3 py-2 sm:px-5'>
                <div className='flex items-center gap-2'>
                  <h3 className='text-muted-foreground text-xs font-semibold tracking-wider uppercase'>
                    {group.categoryName}
                  </h3>
                  <span className='text-muted-foreground/40 font-mono text-xs tabular-nums'>
                    {group.monitors?.length || 0}
                  </span>
                </div>
              </div>

              {group.monitors?.map(
                (monitor: UptimeMonitor, monitorIdx: number) => (
                  <div
                    key={monitor.name}
                    className={cn(
                      'flex items-center justify-between gap-3 px-3 py-2.5 sm:px-5',
                      monitorIdx < (group.monitors?.length || 0) - 1 &&
                        'border-border/40 border-b',
                      groupIdx < groups.length - 1 &&
                        monitorIdx === (group.monitors?.length || 0) - 1 &&
                        'border-border/60 border-b'
                    )}
                  >
                    <div className='min-w-0 space-y-1'>
                      <div className='text-sm font-medium wrap-anywhere'>
                        {monitor.name}
                      </div>
                      <div className='text-muted-foreground flex flex-wrap items-center gap-x-2 text-xs'>
                        <MonitorState status={monitor.status} />
                        {monitor.group && (
                          <span className='wrap-anywhere'>{monitor.group}</span>
                        )}
                      </div>
                    </div>
                    <span className='text-foreground shrink-0 font-mono text-sm font-semibold tabular-nums'>
                      {((monitor.uptime ?? 0) * 100).toFixed(2)}%
                    </span>
                  </div>
                )
              )}
            </div>
          ))}
        </div>
      </ScrollArea>
    </PanelWrapper>
  )
}
