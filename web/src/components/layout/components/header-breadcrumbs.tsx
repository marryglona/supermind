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
import { useLocation } from '@tanstack/react-router'
import { useTranslation } from 'react-i18next'

import { useSidebarView } from '@/hooks/use-sidebar-view'
import { cn } from '@/lib/utils'

import { getNavTrail } from '../lib/nav-trail'

/**
 * Where the current page sits in the navigation, written as a path:
 * `general / overview`. The segments name sidebar groups, which are not pages,
 * so only the last one is marked as the current page and none is a link.
 */
export function HeaderBreadcrumbs(props: { className?: string }) {
  const { t } = useTranslation()
  const href = useLocation({ select: (location) => location.href })
  const { navGroups } = useSidebarView()
  const trail = getNavTrail(navGroups, href)

  if (trail.length === 0) return null

  return (
    <nav
      aria-label={t('Breadcrumb')}
      className={cn('min-w-0', props.className)}
    >
      <ol className='flex min-w-0 items-center gap-1.5 font-mono text-[0.8125rem] lowercase'>
        {trail.map((title, index) => {
          const isCurrent = index === trail.length - 1
          return (
            <li
              key={trail.slice(0, index + 1).join('/')}
              className={cn(
                'flex min-w-0 items-center gap-1.5',
                // The current page keeps its room longest.
                isCurrent ? 'shrink' : 'shrink-[3]'
              )}
            >
              {index > 0 && (
                <span aria-hidden='true' className='text-subtle-foreground'>
                  /
                </span>
              )}
              <span
                aria-current={isCurrent ? 'page' : undefined}
                className={cn(
                  'truncate',
                  isCurrent ? 'text-foreground' : 'text-muted-foreground'
                )}
              >
                {title}
              </span>
            </li>
          )
        })}
      </ol>
    </nav>
  )
}
