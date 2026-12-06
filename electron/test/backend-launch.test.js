const assert = require('node:assert/strict');
const { readFileSync } = require('node:fs');
const path = require('node:path');
const { EventEmitter } = require('node:events');
const { test } = require('node:test');
const vm = require('node:vm');

test('packaged backend launch uses loopback and per-user storage', async () => {
  const paths = { userData: '/profile/SuperMind', logs: '/profile/App Logs' };
  const stop = new Error('intercepted backend launch');
  let launch;
  const modules = {
    electron: { app: { getPath: name => paths[name], whenReady: () => new Promise(() => {}), on() {} } },
    child_process: { spawn(binary, args, options) { launch = { args, options }; throw stop; } },
    fs: { existsSync: () => true },
    path: path.posix,
    http: {},
  };
  const context = vm.createContext({
    require: name => modules[name],
    process: { env: { HOST: '0.0.0.0' }, resourcesPath: '/read-only/resources', platform: 'linux' },
  });
  vm.runInContext(readFileSync(path.join(__dirname, '../main.js'), 'utf8'), context);
  await assert.rejects(vm.runInContext('startServer()', context), err => err === stop);
  assert.deepEqual({ host: launch.options.env.HOST, args: Array.from(launch.args) }, {
    host: '127.0.0.1', args: ['--log-dir', paths.logs],
  });
  assert.equal(launch.options.env.SQLITE_PATH, '/profile/SuperMind/data/supermind.db');
});

// Starts the packaged app with a backend whose status reports serverAddress,
// and records what the app does with Electron.
async function startPackagedApp(serverAddress) {
  const started = { requests: [], loaded: [], windows: [], opened: [], appListeners: {}, permissions: {} };
  let ready;
  const http = {
    get(options, respond) {
      started.requests.push(`${options.hostname}:${options.port}${options.path || ''}`);
      const response = new EventEmitter();
      response.statusCode = 200;
      response.setEncoding = () => {};
      process.nextTick(() => {
        respond(response);
        response.emit('data', JSON.stringify({ success: true, data: { server_address: serverAddress } }));
        response.emit('end');
      });
      return { on() {}, destroy() {} };
    },
  };
  const child = { stdout: { on() {} }, stderr: { on() {} }, on() {} };
  class BrowserWindow {
    constructor(options) { this.webContents = {}; started.windows.push(options); }
    loadURL(url) { started.loaded.push(url); }
    on() {}
  }
  const modules = {
    electron: {
      app: {
        getPath: () => '/profile',
        whenReady: () => ({ then: (callback) => { ready = callback; } }),
        on(name, listener) { started.appListeners[name] = listener; },
      },
      BrowserWindow,
      Tray: class { setToolTip() {} setContextMenu() {} on() {} },
      Menu: { buildFromTemplate: () => ({}) },
      dialog: { showMessageBox: (message) => { throw new Error(message.detail); } },
      session: {
        defaultSession: {
          setPermissionRequestHandler(handler) { started.permissions.request = handler; },
          setPermissionCheckHandler(handler) { started.permissions.check = handler; },
        },
      },
      shell: { openExternal(url) { started.opened.push(url); } },
    },
    child_process: { spawn: () => child },
    fs: { existsSync: () => true },
    path: path.posix,
    http,
  };
  const context = vm.createContext({
    require: name => modules[name],
    process: { env: {}, resourcesPath: '/resources', platform: 'linux' },
    __dirname: '/app',
    URL,
  });
  vm.runInContext(readFileSync(path.join(__dirname, '../main.js'), 'utf8'), context);
  await ready();
  return started;
}

// OAuth providers return to the server address setting, and the sign-in
// binding and session cookies are host-only, so the window opens on that host
// name when it is a loopback name of the backend's own port. The readiness
// check keeps polling 127.0.0.1.
test('packaged window opens on the loopback host name of the server address', async (t) => {
  for (const [serverAddress, expected] of [
    ['http://localhost:3000', 'http://localhost:3000'],
    ['http://LOCALHOST:3000/', 'http://localhost:3000'],
    ['http://127.0.0.1:3000', 'http://127.0.0.1:3000'],
    ['http://localhost:8080', 'http://127.0.0.1:3000'],
    ['http://localhost', 'http://127.0.0.1:3000'],
    ['https://localhost:3000', 'http://127.0.0.1:3000'],
    ['http://[::1]:3000', 'http://127.0.0.1:3000'],
    ['https://gateway.example', 'http://127.0.0.1:3000'],
    ['', 'http://127.0.0.1:3000'],
  ]) {
    await t.test(serverAddress || 'empty', async () => {
      const { loaded, requests } = await startPackagedApp(serverAddress);
      assert.deepEqual(loaded, [expected]);
      assert.deepEqual(requests, ['127.0.0.1:3000', '127.0.0.1:3000/api/status']);
    });
  }
});

// Links and redirects to other sites must not turn an app window, which has no
// address bar and runs the preload, into that site. Only gateway pages and the
// OAuth sign-in that returns to the window stay inside; other web pages open in
// the system browser and other schemes are refused.
test('app windows keep to gateway pages and the OAuth sign-in', async () => {
  const started = await startPackagedApp('http://localhost:3000');
  const window = started.windows[0].webPreferences;
  assert.deepEqual(
    { contextIsolation: window.contextIsolation, nodeIntegration: window.nodeIntegration, sandbox: window.sandbox },
    { contextIsolation: true, nodeIntegration: false, sandbox: true },
  );

  const oauth = 'https://oauth.telegram.org/auth?client_id=1&redirect_uri=http%3A%2F%2Flocalhost%3A3000%2Foauth%2Ftelegram&state=s';
  const foreignOAuth = 'https://evil.example/auth?redirect_uri=https%3A%2F%2Fevil.example%2Fcb&state=s';
  const listeners = {};
  let openWindow;
  let shownURL = 'http://localhost:3000/console/playground';
  started.appListeners['web-contents-created']({}, {
    getURL: () => shownURL,
    on(name, listener) { listeners[name] = listener; },
    setWindowOpenHandler(handler) { openWindow = handler; },
  });
  const navigate = (name, url, isMainFrame = true) => {
    let stays = true;
    listeners[name]({ url, isMainFrame, preventDefault() { stays = false; } });
    return stays;
  };

  const opens = {};
  for (const url of ['https://evil.example/login', 'about:blank', 'http://localhost:3000/console/settings',
    'http://127.0.0.1:3000/', 'file:///etc/passwd', 'javascript:alert(1)', 'ccswitch://v1/import?resource=provider']) {
    opens[url] = openWindow({ url }).action;
  }
  assert.deepEqual({ ...opens }, {
    'https://evil.example/login': 'deny',
    'about:blank': 'allow',
    'http://localhost:3000/console/settings': 'allow',
    'http://127.0.0.1:3000/': 'deny',
    'file:///etc/passwd': 'deny',
    'javascript:alert(1)': 'deny',
    'ccswitch://v1/import?resource=provider': 'deny',
  });

  const fromConsole = {};
  for (const url of ['http://localhost:3000/console/topup', 'https://checkout.example/pay', 'data:text/html,x', oauth, foreignOAuth]) {
    fromConsole[url] = navigate('will-navigate', url);
  }
  assert.deepEqual({ ...fromConsole }, {
    'http://localhost:3000/console/topup': true,
    'https://checkout.example/pay': false,
    'data:text/html,x': false,
    [oauth]: true,
    [foreignOAuth]: false,
  });

  // The OAuth navigation's own redirects and the provider's sign-in pages stay;
  // the provider's links elsewhere leave the app.
  navigate('will-navigate', oauth);
  assert.equal(navigate('will-redirect', 'https://oauth.telegram.org/login?step=1'), true);
  assert.equal(navigate('will-redirect', 'https://evil.example/'), false);
  shownURL = 'https://oauth.telegram.org/login?step=1';
  assert.equal(navigate('will-navigate', 'https://oauth.telegram.org/confirm'), true);
  assert.equal(navigate('will-navigate', 'https://telegram.org/privacy'), false);
  assert.equal(navigate('will-redirect', 'http://localhost:3000/oauth/telegram?code=c&state=s'), true);

  assert.deepEqual(Array.from(started.opened), [
    'https://evil.example/login', 'http://127.0.0.1:3000/', 'ccswitch://v1/import?resource=provider',
    'https://checkout.example/pay', foreignOAuth, 'https://evil.example/', 'https://telegram.org/privacy',
  ]);

  const granted = {};
  for (const url of ['http://localhost:3000/console', 'https://oauth.telegram.org/auth', 'https://evil.example/']) {
    started.permissions.request({}, 'notifications', (allowed) => { granted[url] = allowed; }, { requestingUrl: url });
    granted[`${new URL(url).origin} check`] = started.permissions.check({}, 'geolocation', new URL(url).origin);
  }
  assert.deepEqual({ ...granted }, {
    'http://localhost:3000/console': true,
    'http://localhost:3000 check': true,
    'https://oauth.telegram.org/auth': false,
    'https://oauth.telegram.org check': false,
    'https://evil.example/': false,
    'https://evil.example check': false,
  });
});

test('server address read failures keep the 127.0.0.1 window', async () => {
  const modules = {
    electron: { app: { whenReady: () => new Promise(() => {}), on() {} } },
    child_process: {},
    path: path.posix,
    fs: {},
    http: require('node:http'),
  };
  const context = vm.createContext({ require: name => modules[name], process: { env: {} }, URL });
  vm.runInContext(readFileSync(path.join(__dirname, '../main.js'), 'utf8'), context);
  const server = require('node:http').createServer((request, response) => {
    response.end(request.url === '/api/status' ? 'not json' : '');
  });
  await new Promise(resolve => server.listen(0, '127.0.0.1', resolve));
  const { port } = server.address();
  let malformed;
  try {
    malformed = await vm.runInContext(`readServerAddress(${port})`, context);
  } finally {
    await new Promise(resolve => server.close(resolve));
  }
  const unreachable = await vm.runInContext(`readServerAddress(${port})`, context);
  assert.deepEqual([malformed, unreachable], ['', '']);
  assert.equal(vm.runInContext(`windowURL('${malformed}', 3000, 3000)`, context), 'http://127.0.0.1:3000');
});
