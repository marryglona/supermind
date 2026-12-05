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
      const requests = [];
      const loaded = [];
      let ready;
      const http = {
        get(options, respond) {
          requests.push(`${options.hostname}:${options.port}${options.path || ''}`);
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
        constructor() { this.webContents = {}; }
        loadURL(url) { loaded.push(url); }
        on() {}
      }
      const modules = {
        electron: {
          app: { getPath: () => '/profile', whenReady: () => ({ then: (callback) => { ready = callback; } }), on() {} },
          BrowserWindow,
          Tray: class { setToolTip() {} setContextMenu() {} on() {} },
          Menu: { buildFromTemplate: () => ({}) },
          dialog: { showMessageBox: (message) => { throw new Error(message.detail); } },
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
      assert.deepEqual(loaded, [expected]);
      assert.deepEqual(requests, ['127.0.0.1:3000', '127.0.0.1:3000/api/status']);
    });
  }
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
