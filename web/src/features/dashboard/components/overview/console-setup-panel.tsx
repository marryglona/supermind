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
import { CheckCircleIcon, CircleIcon } from '@phosphor-icons/react'
import { Link } from '@tanstack/react-router'
import { useId } from 'react'
import { useTranslation } from 'react-i18next'

import { buttonVariants } from '@/components/ui/button'
import { Progress } from '@/components/ui/progress'
import type { ConsoleSetupItem } from '@/features/dashboard/hooks/use-console-setup'
import { cn } from '@/lib/utils'

/**
 * A checklist of steps still to do: the super admin's console setup, or a
 * new account's first steps (`title`).
 */
export function ConsoleSetupPanel(props: {
  items: ConsoleSetupItem[]
  title?: string
}) {
  const { t } = useTranslation()
  const headingId = useId()
  const title = props.title ?? t('Console setup')
  const done = props.items.filter((item) => item.done).length
  const total = props.items.length

  return (
    <section
      aria-labelledby={headingId}
      className='bg-card min-w-0 overflow-hidden rounded-lg border'
    >
      <header className='flex min-h-12 items-center gap-3 border-b px-4 py-2.5 sm:px-5'>
        <h2 id={headingId} className='text-ui font-semibold'>
          {title}
        </h2>
        <span className='text-muted-foreground ml-auto font-mono text-xs tabular-nums'>
          {t('{{done}} of {{total}}', { done, total })}
        </span>
      </header>
      <div className='flex flex-col gap-3 p-4 sm:px-5'>
        <Progress
          value={total > 0 ? (done / total) * 100 : 0}
          aria-label={title}
          className='[&_[data-slot=progress-indicator]]:bg-brand'
        />
        <ul className='flex flex-col'>
          {props.items.map((item) => (
            <li key={item.id} className='flex h-8 items-center gap-2.5 text-xs'>
              {item.done ? (
                <CheckCircleIcon
                  aria-hidden='true'
                  className='text-success size-4 shrink-0'
                />
              ) : (
                <CircleIcon
                  aria-hidden='true'
                  className='text-subtle-foreground size-4 shrink-0'
                />
              )}
              <span
                className={cn(
                  'min-w-0 truncate',
                  item.done ? 'text-subtle-foreground' : 'text-foreground'
                )}
              >
                {item.label}
                {item.done && <span className='sr-only'>, {t('Done')}</span>}
              </span>
              {!item.done && item.link && (
                <Link
                  {...item.link}
                  // A named destination reads on its own; "Set up" needs the item.
                  aria-label={
                    item.action
                      ? undefined
                      : t('Set up {{item}}', { item: item.label })
                  }
                  className={cn(
                    buttonVariants({
                      variant: 'link',
                      size: 'sm',
                      className: 'ml-auto px-0',
                    })
                  )}
                >
                  {item.action ?? t('Set up')}
                </Link>
              )}
            </li>
          ))}
        </ul>
      </div>
    </section>
  )
}
