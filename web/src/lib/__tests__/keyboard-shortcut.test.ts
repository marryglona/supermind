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
import { afterEach, expect, test, vi } from 'vitest'

import {
  isPrimaryShortcut,
  primaryShortcutAria,
  primaryShortcutLabel,
} from '../keyboard-shortcut'

function onApple() {
  vi.spyOn(navigator, 'platform', 'get').mockReturnValue('MacIntel')
}

function keydown(init: KeyboardEventInit): KeyboardEvent {
  return new KeyboardEvent('keydown', init)
}

afterEach(() => {
  vi.restoreAllMocks()
})

test('Ctrl is the primary modifier outside Apple devices', () => {
  expect(isPrimaryShortcut(keydown({ key: 'k', ctrlKey: true }), 'k')).toBe(
    true
  )
  expect(isPrimaryShortcut(keydown({ key: 'k', metaKey: true }), 'k')).toBe(
    false
  )
  expect(primaryShortcutLabel('k')).toBe('Ctrl K')
  expect(primaryShortcutAria('k')).toBe('Control+K')
})

test('⌘ is the primary modifier on Apple devices, leaving Ctrl to text editing', () => {
  onApple()

  expect(isPrimaryShortcut(keydown({ key: 'k', metaKey: true }), 'k')).toBe(
    true
  )
  expect(isPrimaryShortcut(keydown({ key: 'k', ctrlKey: true }), 'k')).toBe(
    false
  )
  expect(primaryShortcutLabel('k')).toBe('⌘K')
  expect(primaryShortcutAria('k')).toBe('Meta+K')
})

test('a Cyrillic layout matches by the physical key', () => {
  const event = keydown({ key: 'л', code: 'KeyK', ctrlKey: true })

  expect(isPrimaryShortcut(event, 'k')).toBe(true)
})

test('a Latin layout matches by the letter typed, not the key position', () => {
  // Dvorak types "t" on the physical K key and "k" on the physical V key.
  expect(
    isPrimaryShortcut(keydown({ key: 't', code: 'KeyK', ctrlKey: true }), 'k')
  ).toBe(false)
  expect(
    isPrimaryShortcut(keydown({ key: 'k', code: 'KeyV', ctrlKey: true }), 'k')
  ).toBe(true)
})

test('another modifier or an open input method composition is not the shortcut', () => {
  for (const init of [
    { shiftKey: true },
    { altKey: true },
    { metaKey: true },
    { isComposing: true },
  ]) {
    expect(
      isPrimaryShortcut(keydown({ key: 'k', ctrlKey: true, ...init }), 'k')
    ).toBe(false)
  }
})
