# Frontend billing expressions

The frontend shares expression semantics across views, but each view has its own display rules. The backend (`pkg/billingexpr`) determines actual charges. Browser simulation does not update settings, make requests, or deduct quota.

## Three distinct capabilities

1. **Execution:** the parser and interpreter support the expression, and the required context is available.
2. **Structured display:** the entire expression matches a pricing pattern recognized by the display adapter.
3. **Visual editing:** the form can represent and regenerate the expression without loss.

None implies another. For example, `max(p * 2, 100)` can be simulated, but does not imply an input unit price of 2. Never substitute an empty object, zero, false, or a default tier for unknown request parameters.

## API and data flow

- `compileBillingExpression(source)` returns `ready` with source text, AST, dependencies, and rule locations, or a failure with diagnostics.
- `evaluateBillingExpression(sourceOrCompiled, context)` returns `success` with `cost`, `matchedTier`, and `requestRules`, or `invalid`, `unsupported`, or `missing_context`.
- `display.ts` recognizes complete standard token tiers, task enum tiers supported by the schema, and outer time branches around standard tiers. A task tier comparing against an undeclared enum value is unreachable and skipped; other tiers are still recognized. `task-display.ts` treats such comparisons as always false.
- `structure.ts` splits top-level expressions without loss. Parentheses, operators, and escapes inside strings are not structural elements.
- `condition-display.ts` describes weekday and hour ranges, combined conditions, and their complements using the AST. Details, group tables, logs, and simulation rules share these localized descriptions; only unrecognized conditions fall back to source text.
- In `visual.ts`, `parseVisualBillingDocument(source)` converts the AST into condition branches and price leaves. `serializeVisualBillingDocument(document)` returns complete source or field errors, never a partial expression. The document preserves source text, node identity, source spans, variable presence, and string drafts. Edits are detected by comparison with the source node and applied locally.
- `billing-expr.ts`, `tier-expr.ts`, and `task-expr.ts` remain compatibility entry points. Display adapters preserve field names, order, cost units, and fallback values.

Compilation results are cached by exact source string, up to 128 entries. Each evaluation has fresh execution state; tiers, cached times, and matched rules cannot leak into another request. The interpreter does not use `eval` or `new Function`, resolve JavaScript object members, or access global objects.

`BillingSimulationContext`:

```ts
{
  tokens?: Partial<Record<TokenVariable, number>>
  request?: { body?: unknown; headers?: Record<string, string> }
  usage?: Record<string, unknown>
  now?: Date
}
```

- `tokens` contains normalized billing variables. The simulator does not subtract cached tokens again. `p` and `c` have the same meanings as in the existing estimate inputs.
- The base estimate defaults `len` to `p + cr + cc + cc1h + cc12h`; callers can override it. It does not infer tokens from request JSON.
- If `cc` has a price but `cc1h` or `cc12h` does not, the base estimate follows the backend: it counts the respective writes toward `cc`, at 6/3.75 times the one-hour writes and twice the 12-hour writes. Without a price for `cc` itself, these writes incur no charge.
- Omitting `request` means there is no simulated request context. Explicit `{}` represents a request without headers or body fields. The UI supplies an empty request only after request simulation is enabled.
- `usage` supplies task fields for `u()`. Do not infer task usage from the request body.
- `now` is an absolute instant shared by a single evaluation. When omitted, it defaults to the time evaluation begins.
- Input token counts must be finite and nonnegative. Failed execution returns no usable cost; zero is not a substitute for an error.

## Syntax and backend semantics

The default version and `v1:` support decimal numbers and scientific notation, single- and double-quoted strings with common escapes, `true`, `false`, `nil`, parentheses, `+ - * / %`, comparisons, `!`, `&&`, `||`, and ternary expressions.

Functions: `tier`, `param`, `header`, `has`, `u`, `hour`, `minute`, `weekday`, `month`, `day`, `min`, `max`, `abs`, `ceil`, `floor`.

- Logical operators and conditional branches short-circuit. Conditions must be Boolean; JavaScript truthiness does not apply.
- Numbers and strings do not undergo JavaScript implicit conversion. Division returns a number; modulo requires integer operands. Token and JSON numbers follow backend floating-point semantics.
- `param` trims its path. It supports `a.b`, `items.0.price`, escaped keys, and `items.#` for length. Missing values and JSON null return `nil`; explicit zero, false, and empty strings remain distinct.
- Header names are case-insensitive. Names and values are trimmed; empty names or values are skipped. Missing headers return an empty string.
- `has` distinguishes an empty substring from nil and represents JSON containers as backend `fmt.Sprint` does.
- `u` reads explicit task facts. A missing field returns nil; a missing task context reports `missing_context`.
- The five time functions use the IANA time zone specified in the expression. Hours run from 0–23, minutes from 0–59, Sunday is 0, and months run from 1–12. Empty or invalid zones fall back to UTC. The browser does not support `Local`, which depends on the server process's time zone.
- As on the backend, the rule trace records ternaries only when the condition probes the request or time, both branches are numeric literals, and the fallback is 1. Rules skipped by short-circuit evaluation remain unmatched.

The simulator does not implement all of Expr or GJSON. Advanced queries, pipes, wildcards, arbitrary functions, and object operations are reported as unsupported; the source is preserved. Integer arithmetic beyond JavaScript's safe integer range is not guaranteed to match Go. Limits on expression length, token count, and depth trigger an explicit fallback when exceeded.

## Monetary units

The interpreter returns the raw expression value **without currency, group, or top-up conversions**.

- Tokens: divide by `1_000_000` exactly once to display a per-call cost.
- Tasks: the expression already returns a per-call cost. Do not divide the total by a million. A task token field's `/ 1000000` belongs to the expression itself.
- Display still uses the existing currency, top-up ratio, and group multiplier formatters. Browser simulation does not apply actual quota rounding or saturation.

## Contracts by view

| View                                          | Rules to preserve                                                                                                            |
| --------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------- |
| Model square cards, list prices, cache prices | Without a selected group, use the lowest available multiplier. Otherwise use the selected group's multiplier. Zero is valid. |
| Token summary                                 | Use the first tier and existing field order. Do not calculate a cross-tier minimum or general price range.                   |
| Request multipliers                           | Keep the base price separate from additional rules, including standalone time multipliers.                                   |
| Task summary                                  | The last tier is the base. Keep per-field ranges, include free tiers, and omit the range when prices are equal.              |
| Detail base price                             | Use a multiplier of 1.                                                                                                       |
| Detail group table and full breakdown         | Show all tiers, conditions, and groups. Do not replace them with a summary for the current time.                             |
| Task matrix and examples                      | Preserve the existing matrix, unique complement, and example selection. Shared examples exclude request multipliers.         |
| Usage logs                                    | Prefer backend tiers and rule traces. Match by label first, then by usage facts. Do not infer prices for unknown labels.     |
| Visual editing, snapshots, price sync         | Convert only when lossless. Preserve the original text and existing fallbacks.                                               |
| Special expressions and unconfigured prices   | Preserve special expressions and empty states. Do not extract partial prices.                                                |

The time-branch adapter accepts only an outer condition that depends solely on time, with existing standard token tiers inside its branches. Summaries select the current time branch, then take its first tier even when it is more expensive. Conditions with unknown request parameters do not automatically become ranges.

`getDynamicPricingTiers` and `parseTiersFromExpr` return all tiers; `getCurrentTimePricingTiers` is only for live summaries. Details and logs receive the time condition text with the full tiers. Descriptions retain original time zone identifiers such as `Asia/Shanghai` rather than localized place names. Chinese weekday and time ranges use the local word for “to.” `useBillingTime` shares a minute clock that updates on minute boundaries and page visibility changes. Views without time dependencies do not subscribe; logs never subscribe.

## Editor conventions

The base estimate excludes both request and group multipliers. The separate request simulation panel evaluates the whole expression, including request rules, but still excludes group multipliers. The request body uses `JsonCodeEditor`; headers use `JsonEditor` in string-map mode. An explicit time must be an ISO date-time with a time zone offset. Invalid input invalidates the current result.

The request simulation panel uses the schema's selection control for Boolean task usage and preserves true/false types. This does not change task matrix recognition.

The request context exists only in UI state. Previewing and refreshing the time do not call configuration update callbacks. If a raw expression cannot be converted losslessly, switching to visual mode must not overwrite it with a default price.

The token editor prefers the existing tier form and uses the condition tree document when that form cannot represent the expression. `tryParseVisualConfig` retains its return semantics, and price-sync callers are unchanged. The old form omits zero prices for additional variables when generating source, so even a single tier with an explicit zero cache price uses the document form.

The condition tree editor supports:

- Combinations of `&&`, `||`, and `!` up to the parser's depth limit, the five time functions, and comparisons of `p`, `c`, and `len` with finite nonnegative numbers. Time values must be integers.
- Nested token tiers within condition branches. The else branch is the preceding condition's complement; no separate potentially overlapping or incomplete condition is needed.
- Standard token price leaves `tier(name, variable * price + ...)` and per-call leaves `tier(name, fixed(amount))`, including both in the same tree. Token variables may occur at most once each. Any order of terms and single-term prices are supported.
- A shared range input for paired start/end comparisons that preserves `>`, `>=`, `<`, and `<=` individually. Ranges crossing midnight use “match any.” The hour end boundary supports `< 24`. Other comparisons retain separate condition inputs.
- Tier names saved with string escaping. A missing variable and explicit `cr * 0` are distinct. Currency conversion applies only to price fields, never time periods, token thresholds, or request multipliers.

Without edits, switching modes or currency, simulating, or saving directly preserves the original expression. A price or condition edit replaces just its source span. Structural changes rebuild the affected subtree and preserve parentheses. Additional request rules have separate source state and regenerate only when those rules are edited; time-based pricing tiers do not become request multipliers.

Adding a billing branch copies the current price to both outcomes and leaves the condition blank. Simple tiers and tree price sections both support switching between per-token and per-call billing, retaining the other mode's local draft. A new per-call price starts blank and blocks saving until entered; only an explicit `0` means free. Stored amounts are always USD. The 1K/1M token display unit does not scale per-call prices. Mixed billing summaries and details label each unit separately.

Logs prefer the backend's recorded `billing_unit` and `fixed_price`. Highlighting branches with the same name also checks the unit and fixed price. Empty condition groups, illegal numbers, invalid newly entered time zones, and drafts that fail compilation show errors, block saving and mode switching, and preserve the last valid configuration. Existing time zone identifiers retain backend fallback semantics; new entries must be valid IANA identifiers.

The condition tree uses existing inputs, selectors, and menus. Light blue (match all), purple (match any), and amber (negation) backgrounds, group numbers, and connectors identify group membership. Ordinary conditions stay on a compact single line. Adjacent start/end comparisons within a group may share a range control; this affects only the form and does not create or rewrite AST groups without an edit. Secondary actions go in menus; both branch outcomes identify the destination tier directly.

Expressions outside these editable patterns, including `min`, `max`, nonlinear prices, repeated variables, and request parameter conditions, retain their source. Computability or displayability does not imply editability. Condition editing and price summaries retain their respective condition recognition limits, and both support fixed-price leaves.

## Regression checks

- Go and the browser read the same contract fixtures from `pkg/billingexpr/testdata/frontend_simulation.json`.
- Audio conversion fixtures bind backend-generated input via `conversion` and check both branches and displayed prices via `displayTiers`. Update the contract when the conversion template changes. Equivalent AST variations within supported limits (parentheses, `max` argument order, price multiplication order, audio OR order) must display identically.
- Fix absolute times in tests. Cover peak boundaries, weekends, midnight across a month boundary, and daylight saving time.
- Preserve existing business expectations in pricing, group, task, log, editor, and sync tests.
- Component tests cover explicitly enabling the request panel, JSON and time errors, multiplier results, units, unchanged configuration, and time-based card refresh.
- Do not use full DOM snapshots, network services, or the browser's actual current time to calculate expected results.
