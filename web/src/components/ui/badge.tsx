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
import { mergeProps } from '@base-ui/react/merge-props'
import { useRender } from '@base-ui/react/use-render'

import { cn } from '@/lib/utils'

type BadgeTone = 'neutral' | 'brand' | 'success' | 'warning' | 'danger' | 'info'
type BadgeAppearance = 'subtle' | 'outline' | 'plain'

const BADGE_BASE =
  'group/badge inline-flex h-5 w-fit shrink-0 items-center justify-center gap-1 overflow-hidden rounded-sm border px-1.5 font-mono text-2xs font-medium whitespace-nowrap transition-colors duration-(--motion-feedback) focus-ring [&>svg]:pointer-events-none [&>svg]:size-3!'

// Text on a tinted surface uses the readable form of the tone: --signal for
// brand, --warning-text for warning.
const TONE_TEXT: Record<BadgeTone, string> = {
  neutral: 'text-muted-foreground',
  brand: 'text-signal',
  success: 'text-success',
  warning: 'text-warning-text',
  danger: 'text-destructive',
  info: 'text-info',
}

const APPEARANCE_CLASSES: Record<BadgeAppearance, Record<BadgeTone, string>> = {
  subtle: {
    neutral: 'border-transparent bg-muted [a]:hover:bg-accent',
    brand: 'border-transparent bg-brand-subtle',
    success: 'border-transparent bg-success-subtle',
    warning: 'border-transparent bg-warning-subtle',
    danger: 'border-transparent bg-destructive-subtle',
    info: 'border-transparent bg-info-subtle',
  },
  outline: {
    neutral: 'border-border-strong [a]:hover:bg-accent',
    brand: 'border-brand-border',
    success: 'border-success-border',
    warning: 'border-warning-border',
    danger: 'border-destructive-border',
    info: 'border-info-border',
  },
  plain: {
    neutral: 'border-transparent px-0',
    brand: 'border-transparent px-0',
    success: 'border-transparent px-0',
    warning: 'border-transparent px-0',
    danger: 'border-transparent px-0',
    info: 'border-transparent px-0',
  },
}

function badgeClassName(
  tone: BadgeTone = 'neutral',
  appearance: BadgeAppearance = 'subtle'
) {
  return cn(BADGE_BASE, TONE_TEXT[tone], APPEARANCE_CLASSES[appearance][tone])
}

type BadgeProps = useRender.ComponentProps<'span'> & {
  tone?: BadgeTone
  appearance?: BadgeAppearance
}

function Badge({
  className,
  tone = 'neutral',
  appearance = 'subtle',
  render,
  ...props
}: BadgeProps) {
  return useRender({
    defaultTagName: 'span',
    props: mergeProps<'span'>(
      {
        className: cn(badgeClassName(tone, appearance), className),
      },
      props
    ),
    render,
    state: {
      slot: 'badge',
      tone,
      appearance,
    },
  })
}

export { Badge, badgeClassName }
export type { BadgeAppearance, BadgeTone }
