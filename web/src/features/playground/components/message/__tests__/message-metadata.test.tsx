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
import { cleanup, render, screen } from '@testing-library/react'
import i18next from 'i18next'
import { afterEach, expect, test } from 'vitest'

import ru from '@/i18n/locales/ru.json'

import type { Message } from '../../../types'
import { MessageMetadata } from '../message-metadata'

afterEach(async () => {
  cleanup()
  await i18next.changeLanguage('en')
})

const answer: Message = {
  key: 'answer',
  from: 'assistant',
  versions: [{ id: 'v', content: 'Hi' }],
  status: 'complete',
  durationMs: 1200,
  usage: { model: 'gpt-5-mini', promptTokens: 1478, completionTokens: 160 },
  quota: 639,
}

test('names the model, the tokens and the charged amount under an answer', () => {
  render(<MessageMetadata alignment='left' message={answer} />)

  expect(screen.getByText('gpt-5-mini')).toHaveClass('font-mono')
  expect(screen.getByText('Tokens: 1,478 in / 160 out')).toBeInTheDocument()
  expect(screen.getByText(/^Cost: \$0\.001278$/)).toBeInTheDocument()
  expect(screen.getByText('Response time: 1.20s')).toBeInTheDocument()
})

test('writes the token counts in Russian', async () => {
  i18next.addResourceBundle('ru', 'translation', ru.translation)
  await i18next.changeLanguage('ru')
  render(<MessageMetadata alignment='left' message={answer} />)

  expect(
    screen.getByText(
      // Russian groups digits with a space character.
      /^Токены: 1\s478 на входе \/ 160 на выходе$/
    )
  ).toBeInTheDocument()
})

test('shows no amount until the usage log gives one', () => {
  render(
    <MessageMetadata
      alignment='left'
      message={{ ...answer, quota: undefined }}
    />
  )

  expect(screen.queryByText(/^Cost:/)).not.toBeInTheDocument()
  expect(screen.getByText('gpt-5-mini')).toBeInTheDocument()
})
