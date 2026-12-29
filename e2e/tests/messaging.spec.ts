import { expect, test, type APIRequestContext, type Browser, type Locator, type Page } from '@playwright/test';

// 2つのブラウザ(状態を共有しない、別のブラウザコンテキスト)の間の、1つの流れ(ADR-0006「テストの割り当て」)。
// それぞれが、登録し、ログインし、相手を特定して、最初のメッセージの送信から、即時の表示までを通す。
// 一方は、英語の設定のブラウザで開き、日本語を選んでから、登録を申し込む(LNG-02、LNG-03、LNG-07)。

interface Person {
  contact: string;
  handle: string;
  displayName: string;
  secret: string;
}

const alice: Person = {
  contact: 'alice@example.com',
  handle: 'alice',
  displayName: 'Alice',
  secret: 'e2e alice の、合言葉です',
};
const bob: Person = {
  contact: 'bob@example.com',
  handle: 'bob_2',
  displayName: 'Bob <b>太字</b>',
  secret: 'e2e bob の、合言葉です。',
};

// 連絡先に届いた案内を、テストのための受け口から読み、行き先を返す(AUTH-09)。
async function readConfirmationLink(request: APIRequestContext, contact: string): Promise<string> {
  const api = `${process.env.CHAT_TEST_MAIL_API}/api/v1`;
  const found = await request.get(`${api}/search`, { params: { query: `to:"${contact}"` } });
  expect(found.ok()).toBe(true);
  const { messages } = (await found.json()) as { messages: { ID: string; Subject: string }[] };
  expect(messages.map((mail) => mail.Subject)).toEqual(['登録の手続きのご案内']);

  const mail = await request.get(`${api}/message/${messages[0]?.ID}`);
  expect(mail.ok()).toBe(true);
  const { Text: text } = (await mail.json()) as { Text: string };
  const link = /^http:\/\/localhost:8080\/#confirm=\S+$/m.exec(text)?.[0];
  if (link === undefined) throw new Error('案内に、行き先がない');
  return link;
}

// locale を、言語の設定とするブラウザで、アプリを開く。言語の設定は、必ず指定する。指定しないと、英語になる(ADR-0016)。
async function openApp(browser: Browser, locale: string): Promise<Page> {
  const context = await browser.newContext({ locale });
  const page = await context.newPage();
  await page.goto('/');
  return page;
}

// 英語で示されていることを確かめ、連絡先を入力してから、日本語を選ぶ。文言、題、言語の指定が替わり、入力は、残る(LNG-03、LNG-05)。
async function switchToJapanese(page: Page, person: Person): Promise<void> {
  const root = page.locator('html');
  await expect(page).toHaveTitle('Chat');
  await expect(root).toHaveAttribute('lang', 'en');
  await expect(page.getByRole('region', { name: 'Log in' })).toBeVisible();
  await page.getByRole('region', { name: 'Sign up' }).getByLabel('Email address').fill(person.contact);

  await page.getByRole('button', { name: '日本語' }).click();
  await expect(page).toHaveTitle('チャット');
  await expect(root).toHaveAttribute('lang', 'ja');
  await expect(page.getByRole('region', { name: '登録の申し込み' }).getByLabel('メールアドレス')).toHaveValue(
    person.contact,
  );
}

// 登録を申し込み、案内の行き先を開いて、登録を完了し、ログインする(AUTH-08、AUTH-11、AUTH-19)。
async function registerAndLogin(page: Page, request: APIRequestContext, person: Person): Promise<void> {
  const application = page.getByRole('region', { name: '登録の申し込み' });
  await application.getByLabel('メールアドレス').fill(person.contact);
  await application.getByRole('button', { name: '登録を申し込む' }).click();
  // 案内を送ったことは、受け口が、メールを受け付けた後に、示される。
  await expect(application.getByRole('status')).toHaveText(/^案内を送りました。/);

  await page.goto(await readConfirmationLink(request, person.contact));
  const registration = page.getByRole('region', { name: '登録を続ける' });
  // 資格は、アドレスに、残らない(ADR-0012)。
  await expect(registration).toBeVisible();
  expect(new URL(page.url()).hash).toBe('');
  await registration.getByLabel(/^識別名/).fill(person.handle);
  await registration.getByLabel(/^表示名/).fill(person.displayName);
  await registration.getByLabel(/^パスワード/).fill(person.secret);
  await registration.getByRole('button', { name: '登録する' }).click();
  await expect(page.getByText('登録が完了しました。ログインしてください。')).toBeVisible();

  const login = page.getByRole('region', { name: 'ログイン' });
  await login.getByLabel('メールアドレス').fill(person.contact);
  await login.getByLabel('パスワード').fill(person.secret);
  await login.getByRole('button', { name: 'ログイン' }).click();
  await expect(
    page.getByText(`${person.displayName}(@${person.handle})としてログインしています`, { exact: true }),
  ).toBeVisible();
}

// 相手を、識別名で特定して、会話を開く(CNV-01)。
async function openConversation(page: Page, partner: Person): Promise<void> {
  await page.getByLabel('相手の識別名').fill(partner.handle);
  await page.getByRole('button', { name: '探す' }).click();
  // 表示名は、文字として示される(AUTH-27)。
  await expect(page.getByText(`${partner.displayName}(@${partner.handle})`, { exact: true })).toBeVisible();
  await page.getByRole('button', { name: '会話を開く' }).click();
}

function messages(page: Page): Locator {
  return page.getByRole('list', { name: 'メッセージ' }).getByRole('listitem');
}

async function send(page: Page, body: string): Promise<void> {
  await page.getByRole('textbox', { name: '本文' }).fill(body);
  await page.getByRole('button', { name: '送信', exact: true }).click();
}

// 会話の中のメッセージが、expected の通りに(順序を含めて)示されることを確かめる。
async function expectMessages(page: Page, expected: { sender: Person; body: string }[]): Promise<void> {
  await expect(messages(page)).toHaveCount(expected.length);
  await expect(messages(page).locator('.sender')).toHaveText(expected.map((message) => message.sender.displayName));
  await expect(messages(page).locator('.body')).toHaveText(expected.map((message) => message.body));
  // 送信の日時は、日付と、分までの時刻で示す(MSG-18)。
  for (const time of await messages(page).locator('time').all()) {
    await expect(time).toHaveText(/^\d{4}\/\d{2}\/\d{2} \d{2}:\d{2}$/);
  }
}

test('2つのブラウザで、登録し、ログインし、相手を特定して、最初のメッセージが、即時に示される', async ({
  browser,
  request,
}) => {
  const alicePage = await openApp(browser, 'ja-JP');
  await registerAndLogin(alicePage, request, alice);
  const bobPage = await openApp(browser, 'en-US');
  await switchToJapanese(bobPage, bob);
  await registerAndLogin(bobPage, request, bob);

  // 成立していない会話は、メッセージのない会話として示される(CNV-02)。
  await openConversation(alicePage, bob);
  await expect(alicePage.getByText('メッセージは、まだありません')).toBeVisible();
  await openConversation(bobPage, alice);
  await expect(bobPage.getByText('メッセージは、まだありません')).toBeVisible();

  // Alice が、最初のメッセージを送る。送信した端末に示され、入力欄が空になる(MSG-07)。
  await send(alicePage, 'こんにちは');
  const first = [{ sender: alice, body: 'こんにちは' }];
  await expectMessages(alicePage, first);
  await expect(alicePage.getByRole('textbox', { name: '本文' })).toHaveValue('');
  // 成立していない会話を開いていた Bob に、操作をしなくても、示される(MSG-13、MSG-14)。
  await expectMessages(bobPage, first);

  // Bob が、返信する。双方に、同じ順序で示される(MSG-18)。
  await send(bobPage, 'こんばんは');
  const second = [...first, { sender: bob, body: 'こんばんは' }];
  await expectMessages(bobPage, second);
  await expectMessages(alicePage, second);
});
