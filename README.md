# SuperMind

Self-hosted AI workspace for teams and resellers. Connect model providers, manage API access, and track usage from one dashboard.

## Interface

- English and Russian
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

For a disposable development database only, `CONFIRM_RESET_SETUP=yes make reset-setup` removes setup records, root users and the two setup-mode options. It selects the running dev Compose PostgreSQL service first; otherwise it uses `SQLITE_PATH` or the local `one-api.db`. Check the target before confirming.

For `make dev-api` and other dev Compose commands, export `DEV_POSTGRES_PASSWORD` and `DEV_REDIS_PASSWORD`. Use URL-safe values since these passwords also appear in connection URLs. For an existing PostgreSQL dev volume, use its current password; changing the environment does not rotate the database role.

No official SuperMind website, support endpoint, container registry, or update feed is configured. Build this source rather than installing an upstream release as a SuperMind update.

### Linux system service

For a new systemd installation, install the built binary at `/usr/local/bin/supermind` and `supermind.service` under `/etc/systemd/system/`. The unit runs with a dynamic unprivileged identity and stores its SQLite database and logs under `/var/lib/supermind`. Set environment-specific values in `/etc/supermind/supermind.env` (owned by root, mode `0600`); for a reverse-proxied deployment set `HOST=127.0.0.1`. On an existing installation, preserve the existing database, working directory and secrets with a systemd override before switching units. Starting with an empty state directory will launch first-time setup.

## Docker Compose

Use Docker Compose v2 and a clean source checkout. The Dockerfile requires the project's `LICENSE`, `NOTICE`, and `THIRD-PARTY-LICENSES.md` at its root. If any are missing, stop before upgrading the running stack and obtain the complete source distribution.

Keep the deployment directory (Compose file, `./data`, `./logs`) separate from the checkout: the Dockerfile copies the build context. Copy `docker-compose.yml` into the deployment directory and set `SUPERMIND_BUILD_CONTEXT` to the absolute path of the clean checkout. Keep credentials outside both directories. The commands below are run **in the deployment directory**, in the same shell:

```sh
export SUPERMIND_BUILD_CONTEXT=/absolute/path/to/supermind-source
creds="$HOME/.config/supermind/compose.env"
dc() { docker compose --env-file "$creds" -f docker-compose.yml "$@"; }
# The image runs as UID/GID 10001 and needs writable bind-mount roots.
install -d -o 10001 -g 10001 data logs
```

**New installation only:** generate two independent URL-safe passwords. The app uses them verbatim in connection URLs; use only letters, digits, `-`, `.`, `_`, or `~` (hex is sufficient). Avoid shell environment overrides for `POSTGRES_PASSWORD` and `REDIS_PASSWORD`, which take precedence over the file. Protect this file and keep a secure backup for future restarts.

```sh
mkdir -p "$(dirname "$creds")"
( set -euC; umask 077
  pg=$(openssl rand -hex 32); redis=$(openssl rand -hex 32)
  printf 'POSTGRES_PASSWORD=%s\nREDIS_PASSWORD=%s\n' "$pg" "$redis" > "$creds"
) && dc config --quiet && dc build supermind && dc up -d
dc ps
```

`config --quiet` validates without printing credentials. Open `http://localhost:3000`; the production port is also published on the host's network interfaces.

The production image runs as the unprivileged `supermind` user (`10001:10001`). For an existing Compose deployment, stop only the application before the first non-root start, back up the bind-mounted directories, and grant ownership of those two application mounts to that UID. This preserves the files and database; it does not modify the PostgreSQL volume.

```sh
dc stop supermind
sudo chown -R 10001:10001 ./data ./logs
dc up -d supermind
dc ps
```

Run the ownership command only in the deployment directory containing the existing `data` and `logs` mounts. Do not use `chmod -R 777`, delete either directory, or run `down -v`; keep the same mount paths and Compose project so existing data remains attached. If the directories do not exist yet, create them with `sudo install -d -o 10001 -g 10001 data logs` before `dc up -d`.

### Existing Compose installation

1. Back up PostgreSQL, the bind-mounted data, and your existing configuration. Keep the **same deployment directory and Compose project name**, `pg_data` volume, and mount paths. If you previously used `-p`, additional `-f` files or environment settings, include those in `dc` too. Retain custom service settings, including session and encryption secrets, when merging the new Compose file. Never run `down -v`, prune volumes, or delete `pg_data` to change a password.
2. For a migration **without rotation**, create the protected credentials file above (mode `0600`) with `POSTGRES_PASSWORD` set to the **current password of the existing `root` database role** and `REDIS_PASSWORD` set to the **current Redis password**. For an unmodified legacy stack both were `123456`; use that only to reconnect, then rotate. Do **not** run the new-install generator on an existing stack. PostgreSQL uses `POSTGRES_PASSWORD` only when initializing an empty data directory. If a current password contains URL-reserved characters, keep the working stack running and use the rotation procedure below rather than putting a percent-encoded value into the server password field.
3. Set the clean build context and define `dc` as above. Run `dc config --quiet && dc build supermind` **before** interrupting service. With existing URL-safe passwords, run `dc up -d`, then `dc ps`. Check the dashboard and a record you know existed before the upgrade.

**To rotate existing credentials:** stage and build the new configuration first, with two new URL-safe passwords stored in the protected file. Building does not change the running containers. Schedule a maintenance window; keep the old configuration and passwords for rollback.

```sh
dc stop supermind
dc exec postgres psql -U root -d supermind -c '\password root'
# At the two hidden prompts, enter the exact new POSTGRES_PASSWORD.
dc up -d postgres redis
dc exec postgres psql -h postgres -U root -d supermind -W -c 'SELECT 1'
dc exec redis redis-cli --askpass PING
# Use the new passwords; expect a row containing 1 and PONG, respectively.
```

Only after both checks succeed, restart the application:

```sh
dc up -d supermind
dc ps
```

Changing the role password in the running database preserves the existing volume. Redis reads its new `--requirepass` when Compose recreates the service; `restart` alone does not apply a changed command. If verification fails, keep the app stopped, correct the mismatch and retry. To revert rotation, use `\password root` to restore the previous database password, restore the previous working Redis and app connection settings, then recreate the services in the same project. Do not delete volumes.

## License and attribution

This project is licensed under the GNU Affero General Public License v3.0 (AGPLv3).

Additional terms under AGPLv3 Section 7 apply. Modified versions must preserve the author attribution notice `Frontend design and development by SuperMind contributors.` in the appropriate legal notices and in any prominent about, legal, footer, or attribution location presented by the user interface.

Modified versions that present a user interface must also preserve a visible link to the original project: <https://github.com/SuperMind/supermind>.

Based on [One API](https://github.com/songquanpeng/one-api) (MIT License). Original copyright notices remain in source files.
