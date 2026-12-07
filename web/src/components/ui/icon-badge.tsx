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
import { cva, type VariantProps } from 'class-variance-authority'
import type { ReactNode } from 'react'

import { cn } from '@/lib/utils'

const iconBadgeVariants = cva(
  'flex shrink-0 items-center justify-center [&>svg]:shrink-0',
  {
    variants: {
      tone: {
        neutral: 'bg-muted text-muted-foreground',
        primary: 'bg-brand-subtle text-signal',
        success: 'bg-success-subtle text-success',
        warning: 'bg-warning-subtle text-warning-text',
        info: 'bg-info-subtle text-info',
        destructive: 'bg-destructive-subtle text-destructive',
        'chart-1': 'bg-chart-1/12 text-chart-1-text',
        'chart-3': 'bg-chart-3/12 text-chart-3-text',
        'chart-2': 'bg-chart-2/12 text-chart-2-text',
        'chart-8': 'bg-chart-8/12 text-chart-8-text',
        'chart-4': 'bg-chart-4/12 text-chart-4-text',
      },
      size: {
        xs: 'size-5 rounded-md [&>svg]:size-3',
        sm: 'size-7 rounded-md [&>svg]:size-3.5',
        md: 'size-8 rounded-md [&>svg]:size-4',
        title: 'size-8 rounded-md sm:size-9 [&>svg]:size-4',
        lg: 'size-10 rounded-lg [&>svg]:size-5',
        stat: 'size-5 rounded-md sm:size-7 [&>svg]:size-3 sm:[&>svg]:size-3.5',
      },
    },
    defaultVariants: {
      tone: 'neutral',
      size: 'md',
    },
  }
)

export type IconBadgeTone = NonNullable<
  VariantProps<typeof iconBadgeVariants>['tone']
>

export type IconBadgeSize = NonNullable<
  VariantProps<typeof iconBadgeVariants>['size']
>

interface IconBadgeProps {
  children?: ReactNode
  tone?: IconBadgeTone
  size?: IconBadgeSize
  className?: string
  decorative?: boolean
}

export function IconBadge(props: IconBadgeProps) {
  return (
    <span
      className={cn(
        iconBadgeVariants({ tone: props.tone, size: props.size }),
        props.className
      )}
      aria-hidden={props.decorative ?? true}
    >
      {props.children}
    </span>
  )
}
