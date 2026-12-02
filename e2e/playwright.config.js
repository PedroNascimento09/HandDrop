const path = require('path');
const { defineConfig } = require('@playwright/test');

const root = path.resolve(__dirname, '..');
const tmp = path.join(__dirname, '.tmp');
const received = path.join(tmp, 'received');
const config = path.join(tmp, 'config.json');

module.exports = defineConfig({
  testDir: './tests',
  timeout: 30_000,
  expect: { timeout: 10_000 },
  fullyParallel: false,
  // The settings endpoint is shared by the whole server process; one worker
  // keeps a pause test from overlapping another test's upload.
  workers: 1,
  reporter: process.env.CI ? [['line']] : [['list']],
  use: {
    baseURL: 'http://127.0.0.1:8799',
    trace: 'retain-on-failure',
  },
  webServer: {
    // A real server process, not a mock: the page, its CSP and the multipart
    // upload are all exercised the way a phone exercises them.
    command: `go run ./cmd/handdrop -port 8799 -announce=false -dir "${received}"`,
    cwd: root,
    url: 'http://127.0.0.1:8799/health',
    reuseExistingServer: !process.env.CI,
    timeout: 120_000,
    env: {
      ...process.env,
      HANDDROP_CONFIG: config,
    },
  },
});
