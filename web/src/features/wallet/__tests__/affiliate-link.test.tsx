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

import { AffiliateRewardsCard } from '../components/affiliate-rewards-card'

it('names the read-only referral link field for screen readers', () => {
  render(
    <AffiliateRewardsCard
      user={null}
      affiliateLink='https://example.com/register?aff=abc'
      onTransfer={() => undefined}
    />
  )

  expect(screen.getByRole('textbox', { name: 'Referral link' })).toHaveValue(
    'https://example.com/register?aff=abc'
  )
})
