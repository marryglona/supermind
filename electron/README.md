# SuperMind Electron Desktop App

This directory contains the Electron wrapper for SuperMind, providing a native desktop application with system tray support for Windows, macOS, and Linux.

## Prerequisites

### 1. Go Binary (Required)
Packaging requires a compiled Go binary for the target OS and architecture. Development mode uses a separately started backend instead.

**Option A: Use existing binary (without Go installed)**
```bash
# If you have a pre-built binary (e.g., supermind-macos)
cp ../supermind-macos ../supermind
```

**Option B: Build from source (requires Go)**
Follow the [repository build instructions](../README.md#build) through `go build`, without starting the binary. On Windows use `-o supermind.exe`. Alternatively, `./build.sh` from `electron/` builds the frontend, backend, and desktop package together.

### 2. Electron Dependencies
```bash
cd electron
npm ci
```

## Development

Start the backend, the frontend, and Electron in separate terminals:
```bash
# Repository root
make dev-api

# Repository root
make dev-web

# electron/
npm run dev-app
```

This will:
- Use the Go backend on port 3000
- Use the Rsbuild frontend development server on port 5173
- Open an Electron window with DevTools enabled
- Create a system tray icon (menu bar on macOS)
- Use the dev Compose PostgreSQL volume (`dev_pg_data`); Electron does not start or configure a database in dev mode. The Compose build requires the distribution files listed in the [Docker Compose instructions](../README.md#docker-compose).

## Building for Production

### Quick Build
```bash
# From electron/, build the frontend, Go binary, and desktop package
./build.sh

# Or package an existing binary for the current platform
npm run build

# Platform-specific builds
npm run build:mac    # Creates .dmg and .zip
npm run build:win    # Creates .exe installer
npm run build:linux  # Creates .AppImage and .deb
```

### Build Output
- Built applications are in `electron/dist/`
- macOS: `.dmg` (installer) and `.zip` (portable)
- Windows: `.exe` (installer) and portable exe
- Linux: `.AppImage` and `.deb`

## Configuration

### Port
The packaged backend binds to `127.0.0.1:3000` even if the parent environment sets `HOST`, and answers only to the host names `127.0.0.1` and `localhost` (`ALLOWED_HOSTS`) and the host names of the **Server Address** and payment callback address settings, so a DNS-rebinding page cannot use it. The window opens once the backend reports that it holds the port; if another program already listens there, the app shows the "Port in use" error instead of that program's pages. To change the port, edit `main.js`:
```javascript
const PORT = 3000; // Change to desired port
```

### Server Address and OAuth Sign-in
OAuth providers (Telegram, and plugin logins that redirect) return the browser to the **Server Address** system setting, and the sign-in binding and session cookies only reach the host name that set them. After the backend starts, the window opens on the host name of the Server Address when it is `http://localhost:<PORT>` (the default, `http://localhost:3000`) or `http://127.0.0.1:<PORT>`; any other value keeps the window on `http://127.0.0.1:<PORT>`. Register the provider callback with that same address (for example `http://localhost:3000/oauth/telegram`). If the Server Address names another host, the backend refuses to start an OAuth flow from the window and names the address to open instead; the backend answers to that address's host name, such as a hosts-file alias or a tunnel that keeps the Host header, as soon as the setting is saved. A changed Server Address applies to the window after the app restarts. Sessions and browser storage belong to the window's host name, so changing it signs the window out once.

### Links and External Pages
App windows show only the gateway's own pages: the window's origin and the backend port on the same host name. An OAuth sign-in whose `redirect_uri` returns to the gateway, and the provider's own pages on that https site, also stay in the window so the sign-in cookies reach the callback. Every other web page, including payment checkouts and links in model output, opens in the system browser; `mailto:` and `ccswitch:` links go to their apps, and other schemes are refused. Gateway pages get only the permissions the console uses (clipboard, full screen, microphone, and opening `mailto:` and `ccswitch:` links); other permissions, and every permission for other origins, are denied. The `window.electron` bridge, which carries the data directory path, is offered only to gateway pages, not to the OAuth provider's pages shown in the window.

### Database Location
- **Development**: determined by the separately started backend (PostgreSQL with `make dev-api`).
- **Production**: `data/supermind.db` under Electron's per-user `userData` directory. Backend logs are written to Electron's per-user `logs` directory, outside the installed application. Typical data directories:
  - macOS: `~/Library/Application Support/SuperMind/data/`
  - Windows: `%APPDATA%/SuperMind/data/`
  - Linux: `~/.config/SuperMind/data/`
