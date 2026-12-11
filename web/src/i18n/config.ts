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
import i18n, { type BackendModule, type InitOptions } from 'i18next'
import LanguageDetector from 'i18next-browser-languagedetector'
import { initReactI18next } from 'react-i18next'
import { z } from 'zod'

import { type InterfaceLanguageCode, toIntlLocale } from './languages'
import { zodLocaleError } from './zod-errors'

type LocaleFile = { translation: Record<string, string> }

// Each locale is its own chunk, so the browser downloads only the interface
// language instead of every translation in the entry bundle.
const LOCALE_LOADERS: Record<
  InterfaceLanguageCode,
  () => Promise<{ default: LocaleFile }>
> = {
  en: () => import('./locales/en.json'),
  ru: () => import('./locales/ru.json'),
}

export const localeChunkBackend: BackendModule = {
  type: 'backend',
  init: () => undefined,
  // With two parameters, i18next takes the returned promise instead of a
  // callback.
  read(language: string, namespace: string) {
    const load = LOCALE_LOADERS[language as InterfaceLanguageCode]
    if (!load) {
      throw new Error(`No locale file for "${language}"`)
    }
    return load()
      .then((locale) => locale.default[namespace as 'translation'])
      .catch((error: unknown) => {
        // i18next reports a failed load only in debug mode, and the interface
        // then shows the English source keys: leave a trace of why.
        // eslint-disable-next-line no-console
        console.error(`Failed to load the "${language}" locale:`, error)
        throw error
      })
  },
}

export const i18nOptions: InitOptions = {
  // Russian has every English key (see the locale tests), so a Russian
  // interface does not download English as its fallback. Any other language
  // resolves to English.
  fallbackLng: { ru: [], default: ['en'] },
  supportedLngs: ['en', 'ru'],
  load: 'currentOnly',
  // Read the stored language inside init() rather than on the next tick:
  // main.tsx then runs initializeFrontendCache(), which can clear storage.
  initAsync: false,
  nsSeparator: false, // Allow literal colons in keys (e.g., URLs, labels)
  debug: import.meta.env.DEV,
  interpolation: {
    escapeValue: false, // not needed for react as it escapes by default
  },
  detection: {
    order: ['localStorage', 'navigator'],
    caches: ['localStorage'],
  },
}

// Screen readers pick pronunciation from <html lang>, so keep it in step with
// the interface language (index.html starts with "en").
i18n.on('languageChanged', (language) => {
  document.documentElement.lang =
    toIntlLocale(i18n.resolvedLanguage || language) ?? 'en'
})

/** Settles once the interface language is loaded; render after it. */
export const i18nReady = i18n
  .use(LanguageDetector)
  .use(initReactI18next)
  .use(localeChunkBackend)
  .init(i18nOptions)

// Rules without a message of their own speak the interface language.
z.config({ localeError: zodLocaleError(i18n.t.bind(i18n)) })

export default i18n
