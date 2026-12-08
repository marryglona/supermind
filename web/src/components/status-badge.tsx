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
/* eslint-disable react-refresh/only-export-components */
import type { Icon as PhosphorIcon } from '@phosphor-icons/react'
import * as React from 'react'

import {
  badgeClassName,
  type BadgeAppearance,
  type BadgeTone,
} from '@/components/ui/badge'
import { useCopyToClipboard } from '@/hooks/use-copy-to-clipboard'
import { stringToColor } from '@/lib/colors'
import { cn } from '@/lib/utils'

/** What a variant key means: one of the six status tones, or one of the
 *  chart slots used as a label color for tags, groups and models. A status
 *  is a tinted chip; a label is a neutral outlined chip with a colored dot,
 *  so a label never reads as a status. */
type VariantStyle =
  | { tone: BadgeTone }
  | { slot: 1 | 2 | 3 | 4 | 5 | 6 | 7 | 8 }

const variantStyleMap = {
  success: { tone: 'success' },
  warning: { tone: 'warning' },
  danger: { tone: 'danger' },
  info: { tone: 'info' },
  neutral: { tone: 'neutral' },
  green: { tone: 'success' },
  yellow: { tone: 'warning' },
  red: { tone: 'danger' },
  'light-blue': { tone: 'info' },
  grey: { tone: 'neutral' },
  slate: { tone: 'neutral' },
  pink: { slot: 1 },
  blue: { slot: 2 },
  amber: { slot: 3 },
  purple: { slot: 4 },
  violet: { slot: 4 },
  indigo: { slot: 4 },
  teal: { slot: 5 },
  orange: { slot: 6 },
  cyan: { slot: 7 },
  lime: { slot: 8 },
  'light-green': { slot: 8 },
} as const satisfies Record<string, VariantStyle>

export type StatusVariant = keyof typeof variantStyleMap

const TONE_DOT: Record<BadgeTone, string> = {
  neutral: 'bg-neutral',
  brand: 'bg-brand',
  success: 'bg-success',
  warning: 'bg-warning',
  danger: 'bg-destructive',
  info: 'bg-info',
}

const TONE_TEXT: Record<BadgeTone, string> = {
  neutral: 'text-muted-foreground',
  brand: 'text-signal',
  success: 'text-success',
  warning: 'text-warning-text',
  danger: 'text-destructive',
  info: 'text-info',
}

// Spelled out so Tailwind sees every class.
const SLOT_DOT = {
  1: 'bg-chart-1',
  2: 'bg-chart-2',
  3: 'bg-chart-3',
  4: 'bg-chart-4',
  5: 'bg-chart-5',
  6: 'bg-chart-6',
  7: 'bg-chart-7',
  8: 'bg-chart-8',
} as const

const SLOT_TEXT = {
  1: 'text-chart-1-text',
  2: 'text-chart-2-text',
  3: 'text-chart-3-text',
  4: 'text-chart-4-text',
  5: 'text-chart-5-text',
  6: 'text-chart-6-text',
  7: 'text-chart-7-text',
  8: 'text-chart-8-text',
} as const

function mapVariants<T>(
  pick: (style: VariantStyle) => T
): Record<StatusVariant, T> {
  return Object.fromEntries(
    Object.entries(variantStyleMap).map(([key, style]) => [key, pick(style)])
  ) as Record<StatusVariant, T>
}

/** Solid fill per variant, for dots and bars. */
export const dotColorMap = mapVariants((style) =>
  'tone' in style ? TONE_DOT[style.tone] : SLOT_DOT[style.slot]
)

/** Readable text color per variant. */
export const textColorMap = mapVariants((style) =>
  'tone' in style ? TONE_TEXT[style.tone] : SLOT_TEXT[style.slot]
)

/** Controls the visual style of the badge.
 * - `badge`    — tinted chip (default)
 * - `text`     — plain text, no background or padding, only color
 * - `underline`— plain text with a bottom border underline
 */
export type StatusBadgeType = 'badge' | 'text' | 'underline'

/** Context that lets ancestor components (e.g. MobileCardList field area)
 *  override the badge type without modifying every call site. */
export const StatusBadgeTypeContext =
  React.createContext<StatusBadgeType>('badge')

export interface StatusBadgeProps extends Omit<
  React.HTMLAttributes<HTMLSpanElement>,
  'children'
> {
  label?: string
  children?: React.ReactNode
  icon?: PhosphorIcon
  pulse?: boolean
  /** Leading dot in the variant color. Labels show it unless this is false;
   *  statuses show it only when this is true. */
  showDot?: boolean
  variant?: StatusVariant | null
  size?: 'sm' | 'md' | 'lg' | null
  copyable?: boolean
  copyText?: string
  autoColor?: string
  /** Visual style. Defaults to 'badge'. Can be overridden via StatusBadgeTypeContext. */
  type?: StatusBadgeType
}

export function StatusBadge({
  label,
  children,
  icon: Icon,
  variant,
  size = 'sm',
  pulse = false,
  showDot,
  copyable = true,
  copyText,
  autoColor,
  type: typeProp,
  className,
  onClick,
  ...props
}: StatusBadgeProps) {
  const { copyToClipboard } = useCopyToClipboard()
  const contextType = React.useContext(StatusBadgeTypeContext)
  const type = typeProp ?? contextType

  const computedVariant: StatusVariant = autoColor
    ? stringToColor(autoColor)
    : (variant ?? 'neutral')
  const style: VariantStyle = variantStyleMap[computedVariant]
  const isBadge = type === 'badge'
  const isLabelChip = isBadge && 'slot' in style
  const hasDot = showDot ?? isLabelChip
  let appearance: BadgeAppearance = 'plain'
  if (isLabelChip) {
    appearance = 'outline'
  } else if (isBadge) {
    appearance = 'subtle'
  }

  const handleClick = (e: React.MouseEvent<HTMLSpanElement>) => {
    if (copyable) {
      e.stopPropagation()
      copyToClipboard(copyText || label || '')
    }
    onClick?.(e)
  }

  const content =
    children ??
    (label ? (
      <span className='min-w-0 truncate leading-normal'>{label}</span>
    ) : null)

  const title = copyable
    ? `Click to copy: ${copyText || label || ''}`
    : label || undefined

  return (
    <span
      data-slot='status-badge'
      className={cn(
        badgeClassName('tone' in style ? style.tone : 'neutral', appearance),
        'max-w-full min-w-0 shrink justify-start tracking-normal',
        isLabelChip && 'text-foreground gap-1.5',
        'slot' in style && !isBadge && SLOT_TEXT[style.slot],
        size === 'lg' && 'h-6 gap-1.5',
        size === 'lg' && isBadge && 'px-2',
        type === 'underline' && 'h-auto rounded-none border-b-current pb-px',
        pulse && 'animate-pulse',
        copyable && 'cursor-copy hover:opacity-80',
        className
      )}
      onClick={handleClick}
      title={title}
      {...props}
    >
      {hasDot && (
        <span
          className={cn(
            'inline-block size-1.5 shrink-0 rounded-full',
            dotColorMap[computedVariant]
          )}
          aria-hidden='true'
        />
      )}
      {Icon && <Icon className='size-3.5 shrink-0' />}
      {content}
    </span>
  )
}

export interface StatusBadgeListProps<T> extends Omit<
  React.HTMLAttributes<HTMLDivElement>,
  'children'
> {
  empty?: React.ReactNode
  getKey?: (item: T, index: number) => React.Key
  items: T[]
  max?: number
  moreLabel?: (remaining: number) => string
  renderItem: (item: T, index: number) => React.ReactNode
}

export function StatusBadgeList<T>(props: StatusBadgeListProps<T>) {
  const {
    className,
    empty = <span className='text-muted-foreground text-xs'>-</span>,
    getKey,
    items,
    max = 2,
    moreLabel,
    renderItem,
    ...domProps
  } = props

  if (items.length === 0) {
    return empty
  }

  const displayed = items.slice(0, max)
  const remaining = items.length - max

  return (
    <div
      className={cn(
        'flex max-w-full min-w-0 items-center gap-1 overflow-hidden',
        className
      )}
      {...domProps}
    >
      {displayed.map((item, index) => (
        <React.Fragment key={getKey?.(item, index) ?? index}>
          {renderItem(item, index)}
        </React.Fragment>
      ))}
      {remaining > 0 && (
        <StatusBadge
          label={moreLabel?.(remaining) ?? `+${remaining}`}
          variant='neutral'
          size='sm'
          copyable={false}
          className='shrink-0'
        />
      )}
    </div>
  )
}

export const statusPresets = {
  active: {
    variant: 'success' as const,
    label: 'Active',
  },
  inactive: {
    variant: 'neutral' as const,
    label: 'Inactive',
  },
  invited: {
    variant: 'info' as const,
    label: 'Invited',
  },
  suspended: {
    variant: 'danger' as const,
    label: 'Suspended',
  },
  pending: {
    variant: 'warning' as const,
    label: 'Pending',
    pulse: true,
  },
} as const

export type StatusPreset = keyof typeof statusPresets
