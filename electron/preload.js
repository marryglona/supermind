const { contextBridge } = require('electron');

// The window also shows the OAuth provider's sign-in pages, and the preload
// runs there too. The bridge, with the local data path, is only for the
// gateway's own pages, whose origins the main process passes in.
const appOriginsArgument = process.argv.find((arg) => arg.startsWith('--app-origins=')) || '';
const appOrigins = appOriginsArgument.slice('--app-origins='.length).split(',').filter(Boolean);

if (appOrigins.includes(window.location.origin)) {
  contextBridge.exposeInMainWorld('electron', {
    isElectron: true,
    version: process.versions.electron,
    platform: process.platform,
    versions: process.versions,
    // The data directory path the setup page shows the user.
    dataDir: process.env.ELECTRON_DATA_DIR
  });
}
