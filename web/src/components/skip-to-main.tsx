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
import { useTranslation } from 'react-i18next'

export function SkipToMain() {
  const { t } = useTranslation()
  return (
    <a
      className='bg-primary text-primary-foreground focus-visible:ring-ring fixed start-3 top-2 z-999 -translate-y-52 rounded-md px-4 py-2 text-sm font-medium focus:translate-y-0 focus-visible:ring-2'
      href='#content'
    >
      {t('Skip to Main')}
    </a>
  )
}
