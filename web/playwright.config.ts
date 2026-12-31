import { defineConfig, devices } from '@playwright/test';

const embedded = process.env.DANEEL_E2E_EMBEDDED === '1';

export default defineConfig({
  testDir: './tests/e2e',
  fullyParallel: true,
  retries: process.env.CI ? 2 : 0,
  workers: process.env.CI ? 1 : undefined,
  expect: {
    timeout: process.env.CI ? 10_000 : 5_000,
  },
  reporter: 'list',
  use: {
    baseURL: embedded ? 'http://localhost:8088' : 'http://localhost:5173',
    trace: process.env.CI ? 'on-first-retry' : 'retain-on-failure',
    launchOptions: {
      args: ['--use-gl=angle', '--use-angle=swiftshader', '--enable-unsafe-swiftshader']
    }
  },
  projects: [
    {
      name: 'chromium',
      testIgnore: /knowledge-capture\.spec\.ts/,
      use: { ...devices['Desktop Chrome'] },
    },
    {
      name: 'chromium-mutations',
      testMatch: /knowledge-capture\.spec\.ts/,
      dependencies: ['chromium'],
      use: { ...devices['Desktop Chrome'] },
    },
  ],
  webServer: [
    {
      command: 'node tests/e2e/start-backend.mjs',
      port: 8088,
      reuseExistingServer: false,
      timeout: 300 * 1000,
    },
    ...(embedded ? [] : [{
      command: process.env.DANEEL_E2E_PREVIEW === '1'
        ? 'npm run preview -- --host 127.0.0.1 --port 5173 --strictPort'
        : 'npm run dev -- --strictPort',
      env: { VITE_API_URL: 'http://127.0.0.1:8088' },
      port: 5173,
      reuseExistingServer: false,
    }]),
  ],
});
