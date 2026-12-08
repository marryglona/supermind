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
/**
 * Application shortcuts use the platform's primary modifier: ⌘ on Apple
 * devices, Ctrl elsewhere. Ctrl on a Mac stays with text editing, where
 * Ctrl+K deletes to the end of the line and Ctrl+B moves back a character.
 */

/** ⌘K or Ctrl+K opens and closes the command menu. */
export const COMMAND_MENU_SHORTCUT = 'k'

type NavigatorWithUAData = Navigator & {
  userAgentData?: { platform?: string }
}

/** Whether the device names its primary modifier ⌘ (macOS, iPadOS, iOS). */
function isApplePlatform(): boolean {
  if (typeof navigator === 'undefined') return false
  const nav = navigator as NavigatorWithUAData
  const platform =
    nav.userAgentData?.platform || nav.platform || nav.userAgent || ''
  return /mac|iphone|ipad|ipod/i.test(platform)
}

/**
 * Whether `event` is the primary modifier plus `letter`, with no other
 * modifier held.
 *
 * A layout that types Latin letters is matched by the letter it produces, so
 * Dvorak users press the key labelled K. A layout that types another script
 * (Cyrillic ЙЦУКЕН gives "л" there) is matched by the physical key instead.
 */
export function isPrimaryShortcut(
  event: KeyboardEvent,
  letter: string
): boolean {
  if (event.isComposing || event.altKey || event.shiftKey) return false
  const primaryHeld = isApplePlatform()
    ? event.metaKey && !event.ctrlKey
    : event.ctrlKey && !event.metaKey
  if (!primaryHeld) return false

  const key = event.key.toLowerCase()
  if (/^[a-z]$/.test(key)) return key === letter
  return event.code === `Key${letter.toUpperCase()}`
}

/** How the shortcut is written for people: "⌘K" or "Ctrl K". */
export function primaryShortcutLabel(letter: string): string {
  const upper = letter.toUpperCase()
  return isApplePlatform() ? `⌘${upper}` : `Ctrl ${upper}`
}

/** The shortcut in `aria-keyshortcuts` syntax: "Meta+K" or "Control+K". */
export function primaryShortcutAria(letter: string): string {
  const upper = letter.toUpperCase()
  return isApplePlatform() ? `Meta+${upper}` : `Control+${upper}`
}
