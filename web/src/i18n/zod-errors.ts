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
import type { TFunction } from 'i18next'
import { z } from 'zod'

const fallback = z.locales.en().localeError

/**
 * zod's lowest-priority error map, in the interface language: the message
 * a rule gets when its schema names none. A schema's own message still wins,
 * and an issue not covered here keeps zod's English text.
 */
export function zodLocaleError(t: TFunction): z.core.$ZodErrorMap {
  return (issue) => {
    switch (issue.code) {
      case 'too_small':
        if (issue.origin === 'number' || issue.origin === 'bigint') {
          return issue.inclusive
            ? t('Must be at least {{min}}', { min: issue.minimum })
            : t('Must be greater than {{min}}', { min: issue.minimum })
        }
        if (issue.origin === 'string') {
          return Number(issue.minimum) === 1
            ? t('This field is required')
            : t('Must be at least {{min}} characters', { min: issue.minimum })
        }
        break
      case 'too_big':
        if (issue.origin === 'number' || issue.origin === 'bigint') {
          return issue.inclusive
            ? t('Must be at most {{max}}', { max: issue.maximum })
            : t('Must be less than {{max}}', { max: issue.maximum })
        }
        if (issue.origin === 'string') {
          return t('Must be at most {{max}} characters', { max: issue.maximum })
        }
        break
      case 'invalid_type':
        if (issue.expected === 'number') return t('Enter a number')
        if (issue.expected === 'int') return t('Enter a whole number')
        break
    }
    return fallback(issue)
  }
}
