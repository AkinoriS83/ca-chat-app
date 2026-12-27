import { expect, test, type Browser, type Locator, type Page } from '@playwright/test';

// 2つのブラウザ(状態を共有しない、別のブラウザコンテキスト)の間の、1つの流れ(ADR-0006「テストの割り当て」)。
// 利用者と相手を選び、最初のメッセージの送信から、即時の表示までを通す。

// アプリを開き、利用者を選ぶ(AUTH-01、AUTH-02)。
async function openAs(browser: Browser, name: string): Promise<Page> {
  const context = await browser.newContext();
  const page = await context.newPage();
  await page.goto('/');
  const users = page.getByRole('region', { name: '利用者を選んでください' }).getByRole('button');
  await expect(users).toHaveText(['Alice', 'Bob', 'Carol']);
  await users.filter({ hasText: name }).click();
  await expect(page.getByText(`${name} として操作しています`)).toBeVisible();
  return page;
}

function partners(page: Page): Locator {
  return page.getByRole('region', { name: '相手を選んでください' }).getByRole('button');
}

// 相手を選んで、会話を開く(CNV-01)。
async function openConversation(page: Page, partner: string): Promise<void> {
  await partners(page).filter({ hasText: partner }).click();
}

function messages(page: Page): Locator {
  return page.getByRole('list', { name: 'メッセージ' }).getByRole('listitem');
}

async function send(page: Page, body: string): Promise<void> {
  await page.getByRole('textbox', { name: '本文' }).fill(body);
  await page.getByRole('button', { name: '送信', exact: true }).click();
}

// 会話の中のメッセージが、expected の通りに(順序を含めて)示されることを確かめる。
async function expectMessages(page: Page, expected: { sender: string; body: string }[]): Promise<void> {
  await expect(messages(page)).toHaveCount(expected.length);
  await expect(messages(page).locator('.sender')).toHaveText(expected.map((message) => message.sender));
  await expect(messages(page).locator('.body')).toHaveText(expected.map((message) => message.body));
  // 送信の日時は、日付と、分までの時刻で示す(MSG-18)。
  for (const time of await messages(page).locator('time').all()) {
    await expect(time).toHaveText(/^\d{4}\/\d{2}\/\d{2} \d{2}:\d{2}$/);
  }
}

test('2つのブラウザの間で、最初のメッセージの送信から、即時の表示までを通す', async ({ browser }) => {
  const alice = await openAs(browser, 'Alice');
  const bob = await openAs(browser, 'Bob');

  // 選べる相手は、自分を除く固定ユーザーである(CNV-01)。
  await expect(partners(alice)).toHaveText(['Bob', 'Carol']);
  await expect(partners(bob)).toHaveText(['Alice', 'Carol']);

  // 成立していない会話は、メッセージのない会話として示される(CNV-02)。
  await openConversation(alice, 'Bob');
  await expect(alice.getByText('メッセージは、まだありません')).toBeVisible();
  await openConversation(bob, 'Alice');
  await expect(bob.getByText('メッセージは、まだありません')).toBeVisible();

  // Alice が、最初のメッセージを送る。送信した端末に示され、入力欄が空になる(MSG-07)。
  await send(alice, 'こんにちは');
  const first = [{ sender: 'Alice', body: 'こんにちは' }];
  await expectMessages(alice, first);
  await expect(alice.getByRole('textbox', { name: '本文' })).toHaveValue('');
  // 成立していない会話を開いていた Bob に、操作をしなくても、示される(MSG-13、MSG-14)。
  await expectMessages(bob, first);

  // Bob が、返信する。双方に、同じ順序で示される(MSG-18)。
  await send(bob, 'こんばんは');
  const second = [...first, { sender: 'Bob', body: 'こんばんは' }];
  await expectMessages(bob, second);
  await expectMessages(alice, second);
});
