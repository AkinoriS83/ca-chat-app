import { defineConfig, devices } from '@playwright/test';

// E2Eテストの設定(ADR-0006、ADR-0007)。ブラウザは、Chromium だけである。
//
// サーバーは、成果物と同じ起動点を、同じコンテナの中で起動する。保管先は、テストのための PostgreSQL(ADR-0004)、
// 案内の送り先は、テストのための受け口である(ADR-0013)。
// ブラウザは、受け付ける名前(localhost)で、サーバーを開く(ADR-0003)。
// 保管データは、消さない。テストは、起動し直した PostgreSQL に対して、1回だけ実行する(make e2e)。

for (const name of ['CHAT_TEST_PG_URL', 'CHAT_TEST_PG_PASSWORD_FILE', 'CHAT_TEST_SMTP_ADDR', 'CHAT_TEST_MAIL_API']) {
  if (!process.env[name]) throw new Error(`環境変数 ${name} を、指定していない`);
}

const address = 'localhost:8080';

export default defineConfig({
  testDir: './tests',
  forbidOnly: true,
  retries: 0,
  workers: 1,
  reporter: [['list']],
  timeout: 30_000,
  expect: { timeout: 5_000 },
  use: {
    baseURL: `http://${address}`,
    trace: 'off',
  },
  projects: [{ name: 'chromium', use: { ...devices['Desktop Chrome'] } }],
  webServer: {
    // 接続の指定と、パスワードのファイルの場所は、環境変数から、シェルが渡す。
    command:
      '/app/server -addr 127.0.0.1:8080 -pg-url "$CHAT_TEST_PG_URL" -pg-password-file "$CHAT_TEST_PG_PASSWORD_FILE"' +
      ' -static /app/dist -allowed-host localhost' +
      ` -smtp-addr "$CHAT_TEST_SMTP_ADDR" -mail-from no-reply@localhost -app-url http://${address}/`,
    url: `http://${address}/`,
    reuseExistingServer: false,
    stdout: 'pipe',
    stderr: 'pipe',
  },
});
