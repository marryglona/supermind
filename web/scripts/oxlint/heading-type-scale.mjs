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
// A section heading (h2-h4) that sets its own weight takes the interface type
// scale: `text-title` for a block title or `text-ui` for a subsection
// (web/AGENTS.md 3.10). A heading in `text-sm` or `text-base` ends up smaller
// than the description under it, or larger than the card title above it.
// Captions (uppercase, or `text-xs` and smaller) are a separate style, and a
// `font-mono` heading names data (a model, a key) or is the headline a screen
// opens on, so it keeps its own size.
const headingTag = /^h[2-4]$/
const weight = /(?:^|\s)font-(?:medium|semibold|bold)(?=\s|$)/
const scale =
  /(?:^|\s)(?:text-title|text-ui|font-mono|uppercase|text-xs|text-2xs)(?=\s|$)/

function classStrings(value) {
  if (!value) return []
  if (value.type === 'Literal') return [value.value]
  if (value.type !== 'JSXExpressionContainer') return []
  const expression = value.expression
  if (expression.type === 'Literal') return [expression.value]
  if (expression.type === 'TemplateLiteral') {
    return [expression.quasis.map((quasi) => quasi.value.cooked).join(' ')]
  }
  if (expression.type === 'CallExpression') {
    const strings = expression.arguments
      .filter((argument) => argument.type === 'Literal')
      .map((argument) => argument.value)
    return [strings.join(' ')]
  }
  return []
}

export default {
  rules: {
    'heading-type-scale': {
      meta: {
        type: 'problem',
        schema: [],
        messages: {
          scale:
            'Give this heading the type scale: text-title for a block title or text-ui for a subsection.',
        },
      },
      create(context) {
        return {
          JSXOpeningElement(node) {
            if (node.name.type !== 'JSXIdentifier') return
            if (!headingTag.test(node.name.name)) return
            const attribute = node.attributes.find(
              (item) =>
                item.type === 'JSXAttribute' && item.name.name === 'className'
            )
            if (!attribute) return
            for (const classes of classStrings(attribute.value)) {
              if (typeof classes !== 'string') continue
              if (weight.test(classes) && !scale.test(classes)) {
                context.report({ node: attribute, messageId: 'scale' })
                return
              }
            }
          },
        }
      },
    },
  },
}
