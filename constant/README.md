# The `constant` package (`/constant`)

This package holds **constant definitions** shared across the project. It contains no business logic or project dependencies.

## Files

| File | Purpose |
|----------------------|---------------------------------------------------------------------|
| `azure.go` | Azure constants, including `AzureNoRemoveDotTime`, the cutoff for removing `.` from names. |
| `cache_key.go` | Cache key formats and token field constants for consistent cache naming. |
| `channel_setting.go` | Channel setting keys, such as `proxy` and `force_format`. |
| `context_key.go` | The `ContextKey` type and shared keys for request timing, tokens, channels, and users. |
| `env.go` | Global settings populated at startup from configuration files or environment variables. |
| `finish_reason.go` | `finish_reason` strings returned by OpenAI/GPT requests. |
| `midjourney.go` | Midjourney error codes, actions, and model-to-action mappings. |
| `setup.go` | The `Setup` flag indicating whether initial setup is complete. |
| `task.go` | Task platforms, actions, and model-to-action mappings for services such as Suno and Midjourney. |
| `user_setting.go` | User setting keys and notification types such as email and webhook. |

## Conventions

1. Other packages may import `constant`. This package may import **only the Go standard library**; it must not depend on other project packages.
2. Keep business workflows, database operations, and third-party service calls out of this directory.
3. Give new types descriptive names and describe their purpose in the **Files** table above.

> Check these conventions before committing. Unnecessary dependencies make the code harder to maintain and test.
