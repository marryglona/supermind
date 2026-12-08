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
import { CheckCircleIcon } from '@phosphor-icons/react'
import { useTranslation } from 'react-i18next'

import { StatusBadge } from '@/components/status-badge'

import type { SetupFormValues, SetupStatus } from '../types'

interface CompleteStepProps {
  status?: SetupStatus
  values: SetupFormValues
}

const DATABASE_VARIANT: Record<
  string,
  'info' | 'success' | 'warning' | 'neutral'
> = {
  sqlite: 'warning',
  mysql: 'success',
  postgres: 'success',
}

export function CompleteStep({ status, values }: CompleteStepProps) {
  const { t } = useTranslation()
  const dbType = status?.database_type ?? 'Unknown'
  const databaseVariant = DATABASE_VARIANT[dbType.toLowerCase()] ?? 'neutral'

  return (
    <div className='flex flex-col gap-5'>
      <div className='flex flex-col gap-1.5'>
        <h2 className='flex items-center gap-2 text-lg font-semibold tracking-tight'>
          <CheckCircleIcon className='text-success size-5' aria-hidden='true' />
          {t('Ready to initialize')}
        </h2>
        <p className='text-muted-foreground max-w-lg text-sm text-pretty'>
          {t(
            'Double check the configuration below. Your system will be locked until initialization is complete.'
          )}
        </p>
      </div>

      <dl className='divide-y border-t'>
        <div className='flex flex-col gap-1.5 py-4'>
          <dt className='text-subtle-foreground text-2xs font-mono font-medium tracking-[0.08em] uppercase'>
            {t('Database')}
          </dt>
          <dd className='flex flex-wrap items-center gap-2'>
            <span className='text-sm font-semibold'>{dbType}</span>
            <StatusBadge
              label={dbType}
              variant={databaseVariant}
              copyable={false}
            />
          </dd>
        </div>

        <div className='flex flex-col gap-1.5 pt-4'>
          <dt className='text-subtle-foreground text-2xs font-mono font-medium tracking-[0.08em] uppercase'>
            {t('Administrator account')}
          </dt>
          <dd className='text-sm font-semibold'>
            {status?.root_init
              ? t('Existing account will be reused')
              : values.username || t('Not set yet')}
          </dd>
        </div>
      </dl>
    </div>
  )
}
