import { defineConfig, devices } from '@playwright/test';

const baseURL = 'http://127.0.0.1:18082';
export default defineConfig({
  testDir: './e2e',
  fullyParallel: false,
  forbidOnly: !!process.env.CI,
  retries: 0,
  workers: 1,
  reporter: [['list'], ['html', { outputFolder: 'playwright-report', open: 'never' }], ['junit', { outputFile: 'test-results/junit.xml' }]],
  outputDir: 'test-results/artifacts',
  use: { baseURL, trace: 'retain-on-failure', screenshot: 'only-on-failure', video: 'retain-on-failure', ...devices['Desktop Chrome'] },
  webServer: [
    { command: 'node e2e/mock-elasticsearch.cjs', url: 'http://127.0.0.1:19200/', reuseExistingServer: false, timeout: 30000 },
    { command: 'rm -rf /tmp/inspect-v140-e2e-metrics && rm -f /tmp/inspect-v140-e2e.db* && INSPECTOR_WEBHOOK_ENCRYPTION_KEY=e2e-only-test-key-0123456789abcdef go run .. -listen 127.0.0.1:18082 -db /tmp/inspect-v140-e2e.db -metrics-dir /tmp/inspect-v140-e2e-metrics -metrics-retention 6h', url: `${baseURL}/api/health`, reuseExistingServer: false, timeout: 120000 },
  ],
});
