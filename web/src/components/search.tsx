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
import { MagnifyingGlassIcon } from '@phosphor-icons/react'
import { useTranslation } from 'react-i18next'

import { useSearch } from '@/context/search-provider'
import {
  COMMAND_MENU_SHORTCUT,
  primaryShortcutAria,
  primaryShortcutLabel,
} from '@/lib/keyboard-shortcut'
import { cn } from '@/lib/utils'

import { Button } from './ui/button'

type SearchProps = {
  className?: string
  placeholder?: string
}

/**
 * Opens the command menu. The label and the key hint are direct children, so
 * a compact placement hides them with `[&>span]:hidden` and `[&>kbd]:hidden`
 * and keeps the icon; the accessible name stays in `aria-label`.
 */
export function Search({ className = '', placeholder }: SearchProps) {
  const { t } = useTranslation()
  const { setOpen } = useSearch()
  const resolvedPlaceholder = placeholder ?? t('Search or command')
  return (
    <Button
      variant='outline'
      className={cn(
        'text-muted-foreground w-full max-w-full justify-start gap-1.5 font-normal',
        className
      )}
      onClick={() => setOpen(true)}
      aria-label={resolvedPlaceholder}
      aria-keyshortcuts={primaryShortcutAria(COMMAND_MENU_SHORTCUT)}
      title={resolvedPlaceholder}
    >
      <MagnifyingGlassIcon aria-hidden='true' size={16} />
      <span className='min-w-0 flex-1 truncate text-start'>
        {resolvedPlaceholder}
      </span>
      <kbd
        aria-hidden='true'
        className='bg-muted text-subtle-foreground text-2xs ms-auto shrink-0 rounded-sm border px-0.5 font-mono leading-4'
      >
        {primaryShortcutLabel(COMMAND_MENU_SHORTCUT)}
      </kbd>
    </Button>
  )
}
