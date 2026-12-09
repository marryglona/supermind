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
import { createInstance } from 'i18next'
import LanguageDetector from 'i18next-browser-languagedetector'
import { afterEach, describe, expect, it, vi } from 'vitest'

import { i18nOptions, localeChunkBackend } from '../config'
import en from '../locales/en.json'
import ru from '../locales/ru.json'

afterEach(() => {
  localStorage.clear()
  vi.restoreAllMocks()
  vi.doUnmock('../locales/ru.json')
})

// Starts an interface the way the app does: the language comes from the
// detector (a stored choice first), the translations from the locale chunks.
async function startInterface(storedLanguage?: string) {
  if (storedLanguage) {
    localStorage.setItem('i18nextLng', storedLanguage)
  }
  const i18n = createInstance()
  await i18n
    .use(LanguageDetector)
    .use(localeChunkBackend)
    .init({ ...i18nOptions, debug: false })
  return i18n
}

describe('interface language loading', () => {
  it('downloads only Russian for a Russian interface', async () => {
    const i18n = await startInterface('ru')

    expect(i18n.resolvedLanguage).toBe('ru')
    expect(i18n.t('Priority')).toBe(ru.translation.Priority)
    expect(i18n.hasResourceBundle('en', 'translation')).toBe(false)
  })

  it('downloads only English for an English interface', async () => {
    const i18n = await startInterface('en')

    expect(i18n.resolvedLanguage).toBe('en')
    expect(i18n.t('auth.resetPasswordConfirm.backToLogin')).toBe(
      'Return to login'
    )
    expect(i18n.hasResourceBundle('ru', 'translation')).toBe(false)
  })

  it('gives a browser that asks for ru-RU the Russian locale', async () => {
    vi.spyOn(navigator, 'languages', 'get').mockReturnValue(['ru-RU'])
    vi.spyOn(navigator, 'language', 'get').mockReturnValue('ru-RU')

    const i18n = await startInterface()

    expect(i18n.resolvedLanguage).toBe('ru')
    expect(i18n.t('Priority')).toBe(ru.translation.Priority)
  })

  it('falls back to English for a language the interface does not offer', async () => {
    const i18n = await startInterface('fr')

    expect(i18n.resolvedLanguage).toBe('en')
    expect(i18n.t('auth.resetPasswordConfirm.backToLogin')).toBe(
      'Return to login'
    )
    expect(i18n.hasResourceBundle('fr', 'translation')).toBe(false)
  })

  it('reads the stored language before the caller can change storage', async () => {
    localStorage.setItem('i18nextLng', 'ru')
    const i18n = createInstance()

    const ready = i18n
      .use(LanguageDetector)
      .use(localeChunkBackend)
      .init({ ...i18nOptions, debug: false })
    localStorage.clear()
    await ready

    expect(i18n.resolvedLanguage).toBe('ru')
  })

  it('downloads Russian when the interface switches to it', async () => {
    const i18n = await startInterface('en')

    await i18n.changeLanguage('ru')

    expect(i18n.resolvedLanguage).toBe('ru')
    expect(i18n.t('Priority')).toBe(ru.translation.Priority)
  })

  it('still starts and reports the error when the locale chunk fails to load', async () => {
    vi.resetModules()
    vi.doMock('../locales/ru.json', () => {
      throw new Error('chunk request failed')
    })
    const failingBackend = (await import('../config')).localeChunkBackend
    const logged = vi.spyOn(console, 'error').mockImplementation(() => {})
    localStorage.setItem('i18nextLng', 'ru')

    const i18n = createInstance()
    await i18n
      .use(LanguageDetector)
      .use(failingBackend)
      .init({ ...i18nOptions, debug: false })

    expect(i18n.isInitialized).toBe(true)
    expect(i18n.t('Priority')).toBe('Priority')
    expect(logged).toHaveBeenCalledWith(
      expect.stringContaining('"ru" locale'),
      expect.any(Error)
    )
  })

  // A Russian interface has no English fallback, so a key missing from
  // ru.json would show its raw key instead of the English text.
  it('has a Russian translation for every English key', () => {
    const russianKeys = new Set(Object.keys(ru.translation))

    const missing = Object.keys(en.translation).filter(
      (key) => !russianKeys.has(key)
    )

    expect(missing).toEqual([])
  })
})
