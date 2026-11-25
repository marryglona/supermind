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
import { Link } from '@tanstack/react-router'
import { useTranslation } from 'react-i18next'

import { LanguageSwitcher } from '@/components/language-switcher'
import { ThemeSwitch } from '@/components/theme-switch'
import { Skeleton } from '@/components/ui/skeleton'
import { useSystemConfig } from '@/hooks/use-system-config'

type AuthLayoutProps = {
  children: React.ReactNode
}

export function AuthLayout({ children }: AuthLayoutProps) {
  const { t } = useTranslation()
  const { systemName, logo, loading } = useSystemConfig()

  return (
    <div className='bg-background relative flex min-h-svh flex-col'>
      {/* One soft accent wash behind the card, not decoration: it grounds the
          page the way a rack LED lights a dark room. */}
      <div
        aria-hidden='true'
        className='pointer-events-none absolute inset-x-0 top-0 h-[26rem] bg-[radial-gradient(58%_60%_at_50%_0%,color-mix(in_oklch,var(--primary)_16%,transparent),transparent_72%)]'
      />

      <header className='relative z-10 flex items-center justify-between px-4 py-4 sm:px-6'>
        <Link
          to='/'
          aria-label={t('Go to home')}
          className='inline-flex items-center gap-2.5 transition-opacity hover:opacity-80'
        >
          <div className='border-border bg-card relative size-9 overflow-hidden rounded-xl border'>
            {loading ? (
              <Skeleton className='absolute inset-0 rounded-xl' />
            ) : (
              <img src={logo} alt='' className='size-full object-cover' />
            )}
          </div>
          {loading ? (
            <Skeleton className='h-5 w-28' />
          ) : (
            <span className='text-[0.95rem] font-medium tracking-tight'>
              {systemName}
            </span>
          )}
        </Link>

        <div className='flex items-center gap-1'>
          <LanguageSwitcher />
          <ThemeSwitch />
        </div>
      </header>

      <main className='relative z-10 flex flex-1 items-center justify-center px-4 pb-16'>
        <div className='w-full max-w-[26rem]'>
          <div className='mb-6 space-y-2 text-center'>
            <p className='text-muted-foreground font-mono text-[0.7rem] tracking-[0.22em] uppercase'>
              {t('API gateway')}
            </p>
            <h1 className='text-3xl font-semibold tracking-[-0.03em] text-balance'>
              {t('One key. Every model.')}
            </h1>
            <p className='text-muted-foreground text-sm leading-relaxed text-pretty'>
              {t(
                'Every provider behind a single endpoint, with usage tracked down to the request.'
              )}
            </p>
          </div>

          {/* Auth forms get roomier controls than the dense console: the OAuth
              and social buttons are already h-11, so bare h-8 inputs looked
              shrunken. FormControl overwrites data-slot="input", hence the
              element-level selector. */}
          <div className='border-border bg-card rounded-2xl border p-6 shadow-[0_1px_2px_rgba(0,0,0,0.04)] sm:p-7 [&_input:not([type=checkbox]):not([type=radio])]:h-11 [&_input:not([type=checkbox]):not([type=radio])]:text-base [&_button[type=submit]]:h-11'>
            {children}
          </div>

          <p className='text-muted-foreground mt-6 flex items-center justify-center gap-2 font-mono text-[0.72rem]'>
            <span
              className='bg-success size-1.5 rounded-full'
              aria-hidden='true'
            />
            {t('Encrypted session')}
          </p>
        </div>
      </main>
    </div>
  )
}
