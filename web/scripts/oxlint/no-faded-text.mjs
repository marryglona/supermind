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
// Secondary text colour with an opacity step, e.g. `text-muted-foreground/60`.
// Fading the theme's text tokens drops them below WCAG AA (muted-foreground/60
// is 2.8:1 on a light card); subtle-foreground is the quieter step that still
// passes on every surface. Inactive controls (`disabled:` and the like) and a
// fully hidden `/0` are exempt.
const fadedText = new RegExp(
  '(?:^|[\\s!])((?:[\\w&>*\\[\\]=-]+:)*text-(?:muted|subtle)-foreground/(?!0(?![\\d.]))[\\d.]+)(?=$|[\\s!])',
  'g'
)
const inactive =
  /(?:^|:)(?:[\w-]+-)?(?:disabled|aria-disabled|data-disabled|data-\[disabled\]):/

export default {
  rules: {
    'no-faded-text': {
      meta: {
        type: 'problem',
        schema: [],
        messages: {
          faded:
            "'{{name}}' fades text below AA contrast. Use text-subtle-foreground for a quieter line.",
        },
      },
      create(context) {
        function check(node, text) {
          if (typeof text !== 'string') return
          for (const match of text.matchAll(fadedText)) {
            if (inactive.test(match[1])) continue
            context.report({
              node,
              messageId: 'faded',
              data: { name: match[1] },
            })
            return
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
