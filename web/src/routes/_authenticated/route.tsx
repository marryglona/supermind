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
import { createFileRoute, redirect } from '@tanstack/react-router'

import { AuthenticatedLayout } from '@/components/layout'
import { resolveGuardedAuthentication } from '@/lib/auth-session'

export const Route = createFileRoute('/_authenticated')({
  beforeLoad: async ({ location }) => {
    // The root guard may have skipped its refresh because no session hint was
    // present. That skip is an optimization for public pages and must not
    // decide a protected route, so resolve against the server before
    // redirecting. An in-memory session returns without a request. A refresh
    // that failed temporarily (for example a 429) is thrown for the error
    // page rather than treated as a sign-out.
    const signedIn = await resolveGuardedAuthentication()

    if (!signedIn) {
      // /dashboard is where sign-in lands by default, so carrying it in the
      // URL only produced an ugly ?redirect=%2Fdashboard on the sign-in page.
      const redirectTarget =
        location.href === '/dashboard' ? undefined : location.href
      throw redirect({
        to: '/sign-in',
        search: redirectTarget ? { redirect: redirectTarget } : {},
        replace: true,
      })
    }
  },
  component: AuthenticatedLayout,
})
