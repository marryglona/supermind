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
import { describe, expect, test } from 'vitest'

import {
  resolveLocalizedText,
  type LocalizedTextValue,
} from '../localized-text'

type ResolveCase = {
  name: string
  value: LocalizedTextValue | null | undefined
  language: string
  expected: string
}

const KLING = {
  en: 'Video generation via Kling API',
  zh: 'Kling video generation (Simplified)',
  'zh-TW': 'Kling video generation (Traditional)',
} as const

describe('resolveLocalizedText', () => {
  test.each<ResolveCase>([
    {
      name: 'returns a bare string unchanged so legacy marketplace indexes still render',
      value: 'Video generation via Kling API',
      language: 'zhCN',
      expected: 'Video generation via Kling API',
    },
    {
      name: 'returns the exact BCP-47 tag when the map contains zh-TW',
      value: KLING,
      language: 'zh-TW',
      expected: 'Kling video generation (Traditional)',
    },
    {
      name: 'matches zh-TW case-insensitively when i18next language is zh-tw',
      value: KLING,
      language: 'zh-tw',
      expected: 'Kling video generation (Traditional)',
    },
    {
      name: 'maps the project i18next code zhTW onto the zh-TW map key',
      value: KLING,
      language: 'zhTW',
      expected: 'Kling video generation (Traditional)',
    },
    {
      name: 'falls back from zh-TW to the zh primary subtag when zh-TW is absent',
      value: { en: KLING.en, zh: KLING.zh },
      language: 'zh-TW',
      expected: 'Kling video generation (Simplified)',
    },
    {
      name: 'maps the project i18next code zhCN onto the zh primary subtag',
      value: { en: KLING.en, zh: KLING.zh },
      language: 'zhCN',
      expected: 'Kling video generation (Simplified)',
    },
    {
      name: 'falls back from en-US to en when only the primary tag exists',
      value: { en: KLING.en, zh: KLING.zh },
      language: 'en-US',
      expected: 'Video generation via Kling API',
    },
    {
      name: 'falls back to en when the requested language and its primary tag are absent',
      value: { en: KLING.en, ja: 'Kling video generation (Japanese)' },
      language: 'fr',
      expected: 'Video generation via Kling API',
    },
    {
      name: 'uses the first sorted key when en and the requested language are both absent',
      value: {
        ja: 'Kling video generation (Japanese)',
        fr: 'Génération vidéo Kling',
      },
      language: 'ru',
      expected: 'Génération vidéo Kling',
    },
    {
      name: 'returns an empty string when the value is null',
      value: null,
      language: 'en',
      expected: '',
    },
    {
      name: 'returns an empty string when the value is undefined',
      value: undefined,
      language: 'en',
      expected: '',
    },
    {
      name: 'returns an empty string when the map has no usable entries',
      value: {},
      language: 'zhCN',
      expected: '',
    },
  ])('$name', ({ value, language, expected }) => {
    expect(resolveLocalizedText(value, language)).toBe(expected)
  })
})
