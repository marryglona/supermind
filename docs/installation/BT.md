# Deploy SuperMind from source with the BT (BaoTa) panel

Install Docker from the panel's **Docker** page. In a terminal, run `docker compose version` to confirm that Compose v2 is installed. Use this project's source code and `docker-compose.yml`. New-API in the panel's app store is a separate project and cannot install or update SuperMind.

## New installation

1. Start with a clean, complete source directory. Check that its root contains the files the Dockerfile needs: `LICENSE`, `NOTICE` and `THIRD-PARTY-LICENSES.md`. Stop the build if any are missing.
2. Create a deployment directory outside the public web root and copy the repository's `docker-compose.yml` there. The `./data` and `./logs` mounts are relative to the deployment directory. Keep runtime data and passwords outside the Docker build context.
3. Open a terminal in the deployment directory and follow the [Docker Compose instructions](../../README.md#docker-compose). Set `SUPERMIND_BUILD_CONTEXT` to the absolute source path. Generate `POSTGRES_PASSWORD` and `REDIS_PASSWORD` separately and store them in a protected file. Use `openssl rand -hex 32` for each: both passwords are used directly in connection URLs. Do not paste configuration output containing passwords into panel logs.
4. Using the `dc` command from the README, run `dc config --quiet`, `dc build supermind` and `dc up -d` in order. Check the result with `dc ps`. The published port defaults to `3000`. With the panel's HTTPS reverse proxy, you can bind it to `127.0.0.1:3000:3000`; follow the comments in the Compose file to configure secure cookies and trusted HTTPS origins.

## Update an existing deployment

Back up the database, mounted data and configuration first. Keep the deployment directory, Compose project name, volume names, session secret and encryption secret. Prepare the desired version in a separate source directory and rebuild it; do not pull `supermind:latest`.

Changing `POSTGRES_PASSWORD` does not update the role password in an existing PostgreSQL volume. If you are keeping the passwords, enter the **current** database role and Redis passwords in the protected configuration file. Do not rerun the first-install password generation commands. If you used the old default passwords or need to rotate them, follow the [existing installation migration steps](../../README.md#existing-compose-installation) to change the role password, recreate the Redis container and verify the changes before starting the application. Keep `pg_data` throughout: do not run `down -v` or prune volumes. After updating, open the application through the panel and check that your existing records are accessible.
