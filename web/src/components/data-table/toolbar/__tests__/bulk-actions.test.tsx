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
import { render, screen } from '@testing-library/react'
import { createInstance } from 'i18next'
import { I18nextProvider, initReactI18next } from 'react-i18next'
import { expect, test } from 'vitest'

import en from '@/i18n/locales/en.json'
import ru from '@/i18n/locales/ru.json'

import { useDataTable } from '../../hooks/use-data-table'
import { DataTableBulkActions } from '../bulk-actions'

const rows = [{ id: 1 }, { id: 2 }, { id: 3 }]

function SelectedRows() {
  const { table } = useDataTable({
    data: rows,
    columns: [{ accessorKey: 'id' }],
    enableRowSelection: true,
    getRowId: (row) => String(row.id),
    initialRowSelection: { '1': true, '2': true, '3': true },
  })
  return (
    <DataTableBulkActions table={table}>
      <span />
    </DataTableBulkActions>
  )
}

test.each([
  ['en', '3 selected'],
  ['ru', 'Выбрано: 3'],
])(
  'the selection count reads as one phrase in %s: %s',
  async (language, expected) => {
    const i18n = createInstance()
    await i18n.use(initReactI18next).init({
      lng: language,
      fallbackLng: false,
      nsSeparator: false,
      resources: { en, ru },
      interpolation: { escapeValue: false },
    })

    render(
      <I18nextProvider i18n={i18n}>
        <SelectedRows />
      </I18nextProvider>
    )

    expect(screen.getByRole('toolbar')).toHaveAccessibleDescription(expected)
  }
)
