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
import { CubeIcon, MagnifyingGlassIcon } from '@phosphor-icons/react'
import { Link } from '@tanstack/react-router'
import { useTranslation } from 'react-i18next'

import { EmptyState as SharedEmptyState } from '@/components/empty-state'
import { Button, buttonVariants } from '@/components/ui/button'
import { ROLE } from '@/lib/roles'
import { cn } from '@/lib/utils'
import { useAuthStore } from '@/stores/auth-store'

export interface EmptyStateProps {
  searchQuery?: string
  hasActiveFilters: boolean
  onClearFilters: () => void
}

export function EmptyState(props: EmptyStateProps) {
  const { t } = useTranslation()
  const hasSearch = Boolean(props.searchQuery?.trim())

  return (
    <div className='flex min-h-[320px] flex-col items-center justify-center rounded-lg border border-dashed px-6 py-12 text-center'>
      <MagnifyingGlassIcon className='text-subtle-foreground mb-3 size-10' />

      <h3 className='text-foreground text-title mb-1 font-medium'>
        {t('No models found')}
      </h3>

      <p className='text-muted-foreground text-ui mb-5 max-w-xs'>
        {hasSearch
          ? t(
              'No results for "{{query}}". Try adjusting your search or filters.',
              { query: props.searchQuery }
            )
          : t('No models match your current filters.')}
      </p>

      {(props.hasActiveFilters || hasSearch) && (
        <Button variant='outline' size='sm' onClick={props.onClearFilters}>
          {t('Clear all filters')}
        </Button>
      )}
    </div>
  )
}

/**
 * The catalog lists no model at all, so there is nothing to search or filter:
 * the models of the viewer's groups appear once an enabled channel serves them.
 * An admin can fix it on the Channels page; a client needs an administrator.
 */
export function CatalogEmptyState() {
  const { t } = useTranslation()
  const role = useAuthStore((state) => state.auth.user?.role)
  const isAdmin = (role ?? ROLE.GUEST) >= ROLE.ADMIN

  return (
    <SharedEmptyState
      icon={CubeIcon}
      title={t('No models available')}
      description={
        isAdmin
          ? t(
              'No enabled channel offers a model to your groups yet. Add a channel or enable one, and its models appear here.'
            )
          : t(
              'No models are available to your account yet. Ask your administrator to add one.'
            )
      }
      action={
        isAdmin ? (
          <Link
            to='/channels'
            className={cn(buttonVariants({ variant: 'outline', size: 'sm' }))}
          >
            {t('Open Channels')}
          </Link>
        ) : undefined
      }
      bordered
    />
  )
}
