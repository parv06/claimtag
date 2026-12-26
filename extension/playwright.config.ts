import { defineConfig } from '@playwright/test';
export default defineConfig({
  testDir: 'tests/e2e',
  // Every worker starts a browser and a vault of its own.
  fullyParallel: true,
  workers: process.env.CI ? 2 : 4,
  timeout: 30_000,
  reporter: [['list']],
});
