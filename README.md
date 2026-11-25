# SuperMind

Self-hosted AI workspace for teams and resellers. Connect model providers, manage API access, and track usage from one dashboard.

## Interface

- English, Russian, and Simplified Chinese
- Sign-in and personal dashboard
- Built-in Chat
- Model square and rankings inside the dashboard, controlled through sidebar module settings
- Administration for providers, users, API keys, and subscriptions

## Build

Requirements: Go as specified in `go.mod`, Bun, and Node.js 24 for frontend tests.

```sh
cd web
bun install --frozen-lockfile
bun run build
cd ..
GOWORK=off go build -o supermind .
./supermind --port 3000
```

Open `http://localhost:3000` and complete initial setup. Configure providers and issue an API key in the dashboard. OpenAI-compatible clients use `http://localhost:3000/v1` as their base URL.

No official SuperMind website, support endpoint, container registry, or update feed is configured. Build this source rather than installing an upstream release as a SuperMind update.

## License and attribution

This project is licensed under the GNU Affero General Public License v3.0 (AGPLv3).

Additional terms under AGPLv3 Section 7 apply. Modified versions must preserve the author attribution notice `Frontend design and development by SuperMind contributors.` in the appropriate legal notices and in any prominent about, legal, footer, or attribution location presented by the user interface.

Modified versions that present a user interface must also preserve a visible link to the original project: <https://github.com/SuperMind/supermind>.

Based on [One API](https://github.com/songquanpeng/one-api) (MIT License). Original copyright notices remain in source files.
