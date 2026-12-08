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
import { Input as InputPrimitive } from '@base-ui/react/input'
import * as React from 'react'

import { FIELD_SURFACE } from '@/components/ui/control-styles'
import { cn } from '@/lib/utils'

function Input({ className, type, ...props }: React.ComponentProps<'input'>) {
  return (
    <InputPrimitive
      type={type}
      data-slot='input'
      className={cn(
        FIELD_SURFACE,
        'file:text-foreground h-8 w-full min-w-0 px-2.5 font-mono text-base file:inline-flex file:h-6 file:border-0 file:bg-transparent file:text-xs file:font-medium md:text-[0.8125rem]',
        className
      )}
      {...props}
      onFocus={
        type === 'number'
          ? (event) => {
              props.onFocus?.(event)
              if (
                !event.defaultPrevented &&
                event.currentTarget.valueAsNumber === 0
              ) {
                event.currentTarget.select()
              }
            }
          : props.onFocus
      }
    />
  )
}

export { Input }
