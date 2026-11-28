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
import { afterEach, expect, it } from 'vitest'

import i18n from '../config'

afterEach(async () => {
  await i18n.changeLanguage('en')
})

it('announces the interface language on the html element', async () => {
  await i18n.changeLanguage('ru')
  expect(document.documentElement.lang).toBe('ru')

  await i18n.changeLanguage('en')
  expect(document.documentElement.lang).toBe('en')
})
