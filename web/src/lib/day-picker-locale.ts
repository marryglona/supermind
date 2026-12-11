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
import type { Locale } from 'react-day-picker'
import { enUS, ru } from 'react-day-picker/locale'

import {
  normalizeInterfaceLanguage,
  type InterfaceLanguageCode,
} from '@/i18n/languages'

const DAY_PICKER_LOCALES: Record<InterfaceLanguageCode, Locale> = {
  en: enUS,
  ru,
}

/** The calendar locale (month names, week start) of an interface language. */
export function dayPickerLocale(language?: string | null): Locale {
  return DAY_PICKER_LOCALES[
    normalizeInterfaceLanguage(language) as InterfaceLanguageCode
  ]
}
