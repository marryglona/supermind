# Translation Glossary

Use these English terms and definitions as a reference when translating the project. See also the [French](translation-glossary.fr.md) and [Russian](translation-glossary.ru.md) glossaries for language-specific guidance.

## Core Concepts

| Term | Description |
| --- | --- |
| Ratio | Multiplier used to calculate a price. |
| Token | An API credential or a unit of text processed by a model; see the context notes below. |
| Channel | A connection through which the gateway accesses an API provider. |
| Group | A classification of users or API tokens that affects pricing ratios. |
| Quota | The amount of service available to a user; also called credit in some contexts. |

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
| Top Up | Add quota to an account. |
| Redemption Code | Code that can be exchanged for quota. |

## Channel Management

| Term | Description |
| --- | --- |
| Key | API access key. |
| Priority | Determines which channels are considered first. |
| Weight | Controls load balancing between channels. |
| Proxy | Address of the proxy server. |
| Model Mapping | Replacement of a model name in a request body. |

## Security and Token Terminology

- **Two-Factor Authentication (2FA)** adds a second authentication factor to protect an account.
- **API token** means a credential used to call the API.
- **Text token** means a unit of text processed by a model.
- **Access token** means a credential used to access the system.

If you find inconsistent terminology or have a better translation, open an issue or pull request.
