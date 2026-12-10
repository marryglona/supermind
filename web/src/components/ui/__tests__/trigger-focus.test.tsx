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
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'

import {
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
} from '../collapsible'
import { Tooltip, TooltipContent, TooltipTrigger } from '../tooltip'

// A trigger the keyboard reaches draws focus with the shared ring, also when
// it renders another element or takes its classes from its state.
describe('trigger focus', () => {
  it('a tooltip trigger rendered as another element keeps the ring', async () => {
    render(
      <Tooltip>
        <TooltipTrigger
          render={<time tabIndex={0} className='block truncate' />}
        >
          23 hours ago
        </TooltipTrigger>
        <TooltipContent>2026-12-09 12:47:17</TooltipContent>
      </Tooltip>
    )
    const trigger = screen.getByText('23 hours ago')
    expect(trigger).toHaveClass('focus-ring', 'block', 'truncate')
    await userEvent.tab()
    expect(trigger).toHaveFocus()
  })

  it('a collapsible trigger keeps the ring and its state classes', async () => {
    render(
      <Collapsible>
        <CollapsibleTrigger
          className={(state) => (state.open ? 'is-open' : 'is-closed')}
        >
          Vendors
        </CollapsibleTrigger>
        <CollapsibleContent>OpenAI</CollapsibleContent>
      </Collapsible>
    )
    const trigger = screen.getByRole('button', { name: 'Vendors' })
    expect(trigger).toHaveClass('focus-ring', 'is-closed')
    await userEvent.click(trigger)
    expect(trigger).toHaveClass('focus-ring', 'is-open')
  })
})
