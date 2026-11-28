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
import { describe, expect, it } from 'vitest'

import { isLikelyHtml } from '../content-format'

describe('isLikelyHtml', () => {
  it.each([
    [
      'a Markdown autolink',
      '# Terms\n\nContact us: <https://example.com/contact>',
    ],
    ['a Markdown e-mail autolink', 'Write to <legal@example.com>.'],
    ['comparison operators', 'Limits: a < b and c > d'],
    ['plain Markdown', '# Terms\n\n**bold**\n\n- item'],
  ])('treats %s as Markdown', (_name, content) => {
    expect(isLikelyHtml(content)).toBe(false)
  })

  it.each([
    ['an HTML fragment', '<h1>Terms</h1><p>Some <b>bold</b> text</p>'],
    ['a tag with attributes', '<div class="terms">Text</div>'],
    ['a self-closing tag', 'Line<br/>break'],
    ['a full document', '<!doctype html><html><body>Terms</body></html>'],
  ])('treats %s as HTML', (_name, content) => {
    expect(isLikelyHtml(content)).toBe(true)
  })
})
