const { contextBridge } = require('electron');

// Get the data directory path to display to the user.
// Prefer the path from the main process; otherwise, construct it locally.
function getDataDirPath() {
  // Use the actual path if the main process has set it.
  if (process.env.ELECTRON_DATA_DIR) {
    return process.env.ELECTRON_DATA_DIR;
  }
}

contextBridge.exposeInMainWorld('electron', {
  isElectron: true,
  version: process.versions.electron,
  platform: process.platform,
  versions: process.versions,
  dataDir: getDataDirPath()
});
