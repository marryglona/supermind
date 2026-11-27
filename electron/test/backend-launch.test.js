const assert = require('node:assert/strict');
const { readFileSync } = require('node:fs');
const path = require('node:path');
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
