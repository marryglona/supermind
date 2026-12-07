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

import { IconTelegram } from '@/assets/brand-icons'
import { Button } from '@/components/ui/button'
import { cn } from '@/lib/utils'

import { useOAuthLogin } from '../hooks/use-oauth-login'
import type { SystemStatus } from '../types'

type OAuthProvidersProps = {
  status: SystemStatus | null
  disabled?: boolean
  className?: string
  redirectTo?: string
}

export function OAuthProviders({
  status,
  disabled = false,
  className,
  redirectTo,
}: OAuthProvidersProps) {
  const { t } = useTranslation()
  const { isLoading, handleTelegramLogin } = useOAuthLogin(status, redirectTo)

  if (!status?.telegram_oauth) return null

  return (
    <div className={cn('flex flex-col gap-3', className)}>
      <div className='relative'>
        <div className='absolute inset-0 flex items-center'>
          <span className='w-full border-t' />
        </div>
        <div className='text-2xs relative flex justify-center font-mono font-medium tracking-[0.08em] uppercase'>
          <span className='bg-card text-subtle-foreground px-2'>
            {t('Or continue with')}
          </span>
        </div>
      </div>

      <div className='flex flex-col gap-2'>
        <Button
          variant='outline'
          size='lg'
          type='button'
          disabled={disabled || isLoading}
          onClick={handleTelegramLogin}
          className='w-full'
        >
          <IconTelegram data-icon='inline-start' />
          {t('Continue with Telegram')}
        </Button>
      </div>
    </div>
  )
}
