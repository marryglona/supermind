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
import { SiteFooter } from '@/components/layout/components/site-footer'
import { ThemeSwitch } from '@/components/theme-switch'
import { Card } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { useSystemConfig } from '@/hooks/use-system-config'

type AuthLayoutProps = {
  children: React.ReactNode
}

export function AuthLayout({ children }: AuthLayoutProps) {
  const { t } = useTranslation()
  const { systemName, logo, loading } = useSystemConfig()

  return (
    <div className='bg-background flex min-h-svh flex-col'>
      <header className='flex items-center justify-between gap-4 border-b px-4 py-3 sm:px-8'>
        <Link
          to='/'
          aria-label={t('{{name}}, go to home', { name: systemName })}
          className='focus-visible:ring-ring inline-flex min-w-0 items-center gap-2.5 rounded-md transition-opacity hover:opacity-80 focus-visible:ring-2'
        >
          <div className='bg-card relative size-9 shrink-0 overflow-hidden rounded-lg border'>
            {loading ? (
              <Skeleton className='absolute inset-0 rounded-xl' />
            ) : (
              <img src={logo} alt='' className='size-full object-cover' />
            )}
          </div>
          {loading ? (
            <Skeleton className='h-5 w-28' />
          ) : (
            <span className='truncate text-base font-semibold tracking-tight'>
              {systemName}
            </span>
          )}
        </Link>

        <div className='flex items-center gap-1'>
          <LanguageSwitcher />
          <ThemeSwitch />
        </div>
      </header>

      <main className='mx-auto grid w-full max-w-md flex-1 items-center gap-8 px-4 py-8 lg:max-w-5xl lg:grid-cols-[minmax(0,1fr)_minmax(0,28rem)] lg:gap-16 lg:px-8'>
        <aside className='hidden space-y-5 lg:block'>
          <p className='text-primary flex items-center gap-3 font-mono text-xs tracking-widest uppercase before:h-px before:w-8 before:bg-current'>
            {t('API gateway')}
          </p>
          <p className='max-w-sm text-5xl leading-tight font-semibold tracking-tight text-balance'>
            {t('One key. Every model.')}
          </p>
          <p className='text-muted-foreground text-sm leading-relaxed text-pretty'>
            {t(
              'Every provider behind a single endpoint, with usage tracked down to the request.'
            )}
          </p>
        </aside>

        {/* Auth forms get roomier controls than the dense console: the OAuth
              and social buttons are already h-11, so bare h-8 inputs looked
              shrunken. FormControl overwrites data-slot="input", hence the
              element-level selector. */}
        <Card className='border-t-primary min-w-0 gap-0 overflow-visible border-t-2 p-5 sm:p-8 [&_button[type=submit]]:h-11 [&_input:not([type=checkbox]):not([type=radio])]:h-11 [&_input:not([type=checkbox]):not([type=radio])]:text-base'>
          {children}
        </Card>
      </main>

      <SiteFooter />
    </div>
  )
}
