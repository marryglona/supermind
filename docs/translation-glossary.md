# Translation Glossary

Use these English terms and definitions as a reference when translating the project. See also the [Russian](translation-glossary.ru.md) glossary for language-specific guidance.

## Core Concepts

| Term | Description |
| --- | --- |
| Ratio | Multiplier used to calculate a price. |
| Token | An API credential or a unit of text processed by a model; see the context notes below. |
| Channel | A connection through which the gateway accesses an API provider. |
| Group | A classification of users or API tokens that affects pricing ratios. |
| Balance | Money on a client's account, spent on requests and subscriptions. |
| Spend | What requests have cost; "spent" where a verb reads better. |
| Key limit | How much an API key may spend; a key with no limit is bounded only by the balance or a subscription. |
| Plan allowance | The amount a subscription includes for each reset period, or for its whole term when the plan does not reset. |
| Quota | The internal billing unit. Do not show the word to a client, who reads balance, spend, key limit or plan allowance instead. Admin screens use the same words and name the unit only as "quota units" on a field entered in it, or for events about the unit itself. |

## Models and Billing

| Term | Description |
| --- | --- |
| Prompt / Input | Content sent to a model. |
| Completion / Output | Content returned by a model. |
| Model Ratio | Billing multiplier for a particular model. |
| Completion Ratio | Additional billing multiplier for output. |
| Price per call | A fixed price for one invocation. |
| Pay-as-you-go | Billing based on the quantity used. |
| Per-call billing | Charging a fixed price for each invocation. |

## User Management

| Term | Description |
| --- | --- |
| Root User | Administrator with the highest privileges. |
| Admin User | System administrator. |
| Normal User | User with standard privileges. |
| Top Up | Add money to an account's balance. |
| Redemption Code | Code that adds money to the balance when redeemed. |

## Channel Management

| Term | Description |
| --- | --- |
| Key | API access key. |
| Priority | Determines which channels are considered first. |
| Weight | Controls load balancing between channels. |
| Proxy | Address of the proxy server. |
| Model Mapping | Replacement of a model name in a request body. |

## Placeholders

The text inside an empty field follows one rule in both languages, checked by `web/src/i18n/__tests__/placeholder-text.test.ts`:

- A placeholder never ends with an ellipsis ("..." or "…"). The only exception is a value pattern, where "..." stands for the characters the user types (`org-...`). Progress text such as "Loading..." is not a placeholder and keeps its ellipsis.
- A field that searches a list as the user types reads "Search …": "Search models", "Search by name", "Search by API key" («Поиск моделей», «Поиск по имени», «Поиск по API-ключу»). Do not use "Filter" for it. Such a field shows the magnifying glass at its start (`InputGroup` with `MagnifyingGlassIcon`, as the data table toolbar does); a command menu input (`CommandInput`) draws it itself.
- A criteria field of a filter form that is applied with a button, such as the usage log filters, and a select or combobox name the value they take ("Model Name", "Group") and show no magnifying glass.

## Security and Token Terminology

- **Two-Factor Authentication (2FA)** adds a second authentication factor to protect an account.
- **API token** means a credential used to call the API.
- **Text token** means a unit of text processed by a model.
- **Access token** means a credential used to access the system.

If you find inconsistent terminology or have a better translation, open an issue or pull request.
