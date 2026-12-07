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
const hues =
  'slate|gray|zinc|neutral|stone|red|orange|amber|yellow|lime|green|emerald|teal|cyan|sky|blue|indigo|violet|purple|fuchsia|pink|rose'
const utilities =
  'bg|text|border(?:-[trblxyse])?|ring|fill|stroke|from|to|via|outline|decoration|divide|shadow|accent|caret'
// A color utility that names a Tailwind palette step, e.g. `dark:bg-red-500/10`.
const rawPalette = new RegExp(
  `(?:^|[\\s:!])((?:${utilities})-(?:${hues})-(?:50|[1-9]00|950)(?:/\\d+)?)(?=$|[\\s!])`
)

export default {
  rules: {
    'no-raw-palette': {
      meta: {
        type: 'problem',
        schema: [],
        messages: {
          raw: "'{{name}}' is a raw palette color. Use a theme token: success, warning-text, destructive, info, brand, signal, chart-N or a neutral such as muted-foreground.",
        },
      },
      create(context) {
        function check(node, text) {
          if (typeof text !== 'string') return
          const match = rawPalette.exec(text)
          if (match) {
            context.report({ node, messageId: 'raw', data: { name: match[1] } })
          }
        }
        return {
          Literal: (node) => check(node, node.value),
          TemplateElement: (node) => check(node, node.value.cooked),
        }
      },
    },
  },
}
