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
// A control the keyboard reaches by hand (a <button>, or an element with
// tabIndex 0) shows focus with the shared utilities: `focus-ring` for an
// action, `focus-field` for a field (web/AGENTS.md 3.10). Without one the
// browser draws its default outline in the base layer's half-transparent ring
// colour, one pixel wide, and `outline-none` takes even that away.
// An element given as `render` to a component that draws the ring itself is
// left to it, and a className built from a variable is not judged.
const focusStyle = /(?:^|\s)!?(?:focus-ring|focus-field)!?(?=\s|$)/
const ringOwners = new Set(['TooltipTrigger', 'CollapsibleTrigger', 'Item'])

function attribute(node, name) {
  return node.attributes.find(
    (item) => item.type === 'JSXAttribute' && item.name.name === name
  )
}

// Whether a tabIndex value can be 0: a literal, or a branch of a condition.
function canBeZero(node) {
  switch (node?.type) {
    case 'Literal':
      return Number(node.value) === 0
    case 'JSXExpressionContainer':
      return canBeZero(node.expression)
    case 'ConditionalExpression':
      return canBeZero(node.consequent) || canBeZero(node.alternate)
    case 'LogicalExpression':
      return canBeZero(node.left) || canBeZero(node.right)
    default:
      return false
  }
}

// Whether a tabIndex value always takes the element out of the tab order.
function alwaysNegative(node) {
  switch (node?.type) {
    case 'Literal':
      return Number(node.value) < 0
    case 'JSXExpressionContainer':
      return alwaysNegative(node.expression)
    case 'UnaryExpression':
      return node.operator === '-' && node.argument.type === 'Literal'
    default:
      return false
  }
}

// Whether a className expression always carries a focus utility: 'yes',
// 'no', or 'unknown' when part of it is not written out (a variable).
function hasFocus(node) {
  switch (node?.type) {
    case 'Literal':
      return typeof node.value === 'string' && focusStyle.test(node.value)
        ? 'yes'
        : 'no'
    case 'JSXExpressionContainer':
      return hasFocus(node.expression)
    case 'TemplateLiteral':
      return any([
        node.quasis.some((quasi) => focusStyle.test(quasi.value.cooked))
          ? 'yes'
          : 'no',
        ...node.expressions.map(hasFocus),
      ])
    case 'CallExpression':
      return any(node.arguments.map(hasFocus))
    case 'ArrayExpression':
      return any(node.elements.map(hasFocus))
    // `open && 'focus-ring'` has a branch without it.
    case 'LogicalExpression':
      if (node.operator === '&&') {
        return hasFocus(node.right) === 'unknown' ? 'unknown' : 'no'
      }
      return every([hasFocus(node.left), hasFocus(node.right)])
    case 'ConditionalExpression':
      return every([hasFocus(node.consequent), hasFocus(node.alternate)])
    default:
      return 'unknown'
  }
}

// One part with the utility is enough when every part always applies.
function any(results) {
  if (results.includes('yes')) return 'yes'
  return results.includes('unknown') ? 'unknown' : 'no'
}

// Each branch needs it when only one of them applies.
function every(results) {
  if (results.includes('no')) return 'no'
  return results.includes('unknown') ? 'unknown' : 'yes'
}

function renderOwner(node) {
  const container = node.parent?.parent
  if (
    container?.type !== 'JSXExpressionContainer' ||
    container.parent?.type !== 'JSXAttribute' ||
    container.parent.name.name !== 'render'
  ) {
    return undefined
  }
  const owner = container.parent.parent.name
  return owner.type === 'JSXIdentifier' ? owner.name : undefined
}

export default {
  rules: {
    'focus-style': {
      meta: {
        type: 'problem',
        schema: [],
        messages: {
          focus:
            'Show keyboard focus on this control: focus-ring for an action, focus-field for a field.',
        },
      },
      create(context) {
        return {
          JSXOpeningElement(node) {
            if (node.name.type !== 'JSXIdentifier') return
            const tag = node.name.name
            if (!/^[a-z]/.test(tag)) return
            const tabIndex = attribute(node, 'tabIndex')
            const reachable =
              tag === 'button'
                ? !alwaysNegative(tabIndex?.value)
                : canBeZero(tabIndex?.value)
            if (!reachable || ringOwners.has(renderOwner(node))) return
            const className = attribute(node, 'className')
            if (className && hasFocus(className.value) !== 'no') return
            context.report({ node: className ?? node, messageId: 'focus' })
          },
        }
      },
    },
  },
}
