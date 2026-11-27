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
import { render, screen } from '@testing-library/react'
import { expect, it } from 'vitest'

import { ProfileHeader } from '../components/profile-header'

it('wraps a long display name rather than squeezing it between identity badges on mobile', () => {
  const displayName = 'Operations-Europe-Enterprise-Account-Administrator'
  render(
    <ProfileHeader
      loading={false}
      profile={{
        id: 12,
        username: 'ops',
        display_name: displayName,
        group: 'default',
        role: 10,
        quota: 10,
        used_quota: 0,
        request_count: 0,
        status: 1,
        aff_count: 0,
        aff_quota: 0,
        aff_history_quota: 0,
        created_time: 0,
      }}
    />
  )
  expect(screen.getByRole('heading', { name: displayName })).toHaveClass(
    'basis-full',
    '[overflow-wrap:anywhere]'
  )
  expect(screen.getByText('User ID 12')).toBeVisible()
})
