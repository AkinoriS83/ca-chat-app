import { expect, test, type APIRequestContext, type Browser, type Locator, type Page } from '@playwright/test';

// 2つのブラウザ(状態を共有しない、別のブラウザコンテキスト)の間の、1つの流れ(ADR-0006「テストの割り当て」)。
// それぞれが、登録し、ログインし、相手を特定して、最初のメッセージの送信から、即時の表示までを通す。
// 一方は、英語の設定のブラウザで開き、日本語を選んでから、登録を申し込む(LNG-02、LNG-03、LNG-07)。登録の後に、秘密を
// 再設定して、新しい秘密で、ログインする(AUTH-28、AUTH-30)。もう一方は、ログインの後に、連絡先を変更し、ログアウトして、
// 新しい連絡先で、ログインする(AUTH-49、AUTH-51)。最初のメッセージで、受け取った側の一覧に、会話が現れ、アプリを
// 開き直した後に、一覧から、その会話を開く(CNV-09、CNV-10)。受け取った側が、ログアウトし、ログインし直して、
// 相手の画面に示されるプレゼンスが、そのたびに変わる(PRES-01、PRES-04、PRES-05)。最後に、一方が、相手をブロックし、相手の
// 送信と、相手の特定が、拒否され、解除の後に、送信できる(BLK-01、BLK-06、BLK-08、MSG-23、CNV-04)。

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
const aliceAfterChange: Person = { ...alice, contact: 'alice.new@example.com' };
const bob: Person = {
  contact: 'bob@example.com',
  handle: 'bob_2',
  displayName: 'Bob <b>太字</b>',
  secret: 'e2e bob の、合言葉です。',
};
const bobAfterReset: Person = { ...bob, secret: 'e2e bob の、新しい合言葉です。' };

// 連絡先に届いた、その件名の案内を、テストのための受け口から読み、本文を返す(AUTH-09)。
// 再設定と、連絡先の変更の案内は、応答の後に送られるため、届くまで、取得を繰り返して待つ(ADR-0013)。
async function readNotice(request: APIRequestContext, contact: string, subject: string): Promise<string> {
  const api = `${process.env.CHAT_TEST_MAIL_API}/api/v1`;
  let ids: string[] = [];
  await expect(async () => {
    const found = await request.get(`${api}/search`, {
      params: { query: `to:"${contact}" subject:"${subject}"` },
    });
    expect(found.ok()).toBe(true);
    const { messages } = (await found.json()) as { messages: { ID: string; Subject: string }[] };
    expect(messages.map((mail) => mail.Subject)).toEqual([subject]);
    ids = messages.map((mail) => mail.ID);
  }).toPass({ timeout: 10_000 });

  const mail = await request.get(`${api}/message/${ids[0]}`);
  expect(mail.ok()).toBe(true);
  const { Text: text } = (await mail.json()) as { Text: string };
  return text;
}

// 案内の本文から、行き先を取り出す。kind は、断片の先頭にある、資格の種類である(ADR-0012)。
function linkIn(text: string, kind: 'confirm' | 'reset' | 'contact'): string {
  const link = text.split(/\r?\n/).find((line) => line.startsWith(`http://localhost:8080/#${kind}=`));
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

// 英語で示されていることを確かめ、登録の申し込みの画面で、連絡先を入力してから、日本語を選ぶ。文言、題、言語の指定が替わり、入力は、残る(LNG-03、LNG-05)。
async function switchToJapanese(page: Page, person: Person): Promise<void> {
  const root = page.locator('html');
  await expect(page).toHaveTitle('Chat');
  await expect(root).toHaveAttribute('lang', 'en');
  await expect(page.getByRole('region', { name: 'Log in', exact: true })).toBeVisible();
  await page.getByRole('button', { name: 'Go to sign-up' }).click();
  await page.getByRole('region', { name: 'Sign up' }).getByLabel('Email address').fill(person.contact);

  await page.getByRole('button', { name: '日本語' }).click();
  await expect(page).toHaveTitle('チャット');
  await expect(root).toHaveAttribute('lang', 'ja');
  await expect(page.getByRole('region', { name: '登録の申し込み' }).getByLabel('メールアドレス')).toHaveValue(
    person.contact,
  );
}

// 登録の申し込みの画面から、登録を申し込み、案内の行き先を開いて、登録を完了する(AUTH-08、AUTH-11)。
async function register(page: Page, request: APIRequestContext, person: Person): Promise<void> {
  const application = page.getByRole('region', { name: '登録の申し込み' });
  await application.getByLabel('メールアドレス').fill(person.contact);
  await application.getByRole('button', { name: '登録を申し込む' }).click();
  // 案内を送ったことは、受け口が、メールを受け付けた後に、示される。
  await expect(application.getByRole('status')).toHaveText(/^案内を送りました。/);

  await page.goto(linkIn(await readNotice(request, person.contact, '登録の手続きのご案内'), 'confirm'));
  const registration = page.getByRole('region', { name: '登録を続ける' });
  // 資格は、アドレスに、残らない(ADR-0012)。
  await expect(registration).toBeVisible();
  expect(new URL(page.url()).hash).toBe('');
  await registration.getByLabel(/^識別名/).fill(person.handle);
  await registration.getByLabel(/^表示名/).fill(person.displayName);
  await registration.getByLabel(/^パスワード/).fill(person.secret);
  await registration.getByRole('button', { name: '登録する' }).click();
  await expect(page.getByText('登録が完了しました。ログインしてください。')).toBeVisible();
}

// 再設定を申し込み、案内の行き先を開いて、person の秘密に、再設定する(AUTH-28、AUTH-30)。
async function resetSecret(page: Page, request: APIRequestContext, person: Person): Promise<void> {
  await page.getByRole('button', { name: 'パスワードの再設定へ' }).click();
  const application = page.getByRole('region', { name: 'パスワードの再設定' });
  await application.getByLabel('メールアドレス').fill(person.contact);
  await application.getByRole('button', { name: '再設定を申し込む' }).click();
  await expect(application.getByRole('status')).toHaveText(/^案内を送りました。/);

  await page.goto(linkIn(await readNotice(request, person.contact, 'パスワードの再設定のご案内'), 'reset'));
  const reset = page.getByRole('region', { name: '再設定を続ける' });
  // 資格は、アドレスに、残らない(ADR-0012)。
  await expect(reset).toBeVisible();
  expect(new URL(page.url()).hash).toBe('');
  await reset.getByLabel(/^新しいパスワード/).fill(person.secret);
  await reset.getByRole('button', { name: '再設定する' }).click();
  await expect(page.getByText('パスワードを再設定しました。新しいパスワードで、ログインしてください。')).toBeVisible();
  // 再設定されたことを、連絡先へ知らせる(AUTH-09)。
  await readNotice(request, person.contact, 'パスワードが再設定されました');
}

// ログインする(AUTH-19)。
async function logIn(page: Page, person: Person): Promise<void> {
  const login = page.getByRole('region', { name: 'ログイン', exact: true });
  await login.getByLabel('メールアドレス').fill(person.contact);
  await login.getByLabel('パスワード').fill(person.secret);
  await login.getByRole('button', { name: 'ログイン' }).click();
  // ログインしている利用者の、表示名と識別名が、文字として示される(AUTH-23、AUTH-27)。
  await expect(page.getByRole('region', { name: 'ログインしている利用者' })).toContainText(
    `${person.displayName} @${person.handle}`,
  );
}

// ログインしている person の連絡先を、next の連絡先に変更する。新しい連絡先に届いた案内の行き先を開いて、確認を完了する
// (AUTH-49、AUTH-51)。
async function changeContact(page: Page, request: APIRequestContext, person: Person, next: Person): Promise<void> {
  // 選んだ編集、1つだけが示される。
  await page.getByRole('button', { name: 'プロフィールを編集する' }).click();
  await expect(page.getByRole('region', { name: 'プロフィールの編集' })).toBeVisible();
  await page.getByRole('button', { name: 'メールアドレスを変更する' }).click();
  await expect(page.getByRole('region', { name: 'プロフィールの編集' })).toHaveCount(0);
  const application = page.getByRole('region', { name: 'メールアドレスの変更' });
  await application.getByLabel('新しいメールアドレス').fill(next.contact);
  await application.getByLabel('現在のパスワード').fill(person.secret);
  await application.getByRole('button', { name: '変更を申し込む' }).click();
  await expect(application.getByRole('status')).toHaveText(/^案内を送りました。/);

  await page.goto(linkIn(await readNotice(request, next.contact, 'メールアドレスの変更のご案内'), 'contact'));
  // ログイン状態があるため、確認を完了する画面が、ログインしている利用者とともに、示される(AUTH-23)。
  const confirmation = page.getByRole('region', { name: 'メールアドレスの変更の確認' });
  await expect(
    confirmation.getByText(`${person.displayName}(@${person.handle})のメールアドレスを、変更します`),
  ).toBeVisible();
  // 資格は、アドレスに、残らない(ADR-0012)。
  expect(new URL(page.url()).hash).toBe('');
  await confirmation.getByRole('button', { name: '変更を完了する' }).click();
  await expect(page.getByText('メールアドレスを変更しました。')).toBeVisible();
}

// ログアウトする(AUTH-25)。
async function logOut(page: Page): Promise<void> {
  await page.getByRole('button', { name: 'ログアウト' }).click();
  await expect(page.getByRole('region', { name: 'ログイン', exact: true })).toBeVisible();
}

// 相手を、識別名で特定して、会話を開く。1回の操作で、開く(CNV-01)。
async function openConversation(page: Page, partner: Person): Promise<void> {
  await page.getByLabel('相手の識別名').fill(partner.handle);
  await page.getByRole('button', { name: '会話を開く' }).click();
  // 開いた会話に、相手の表示名と識別名が示される。表示名は、文字として示される(AUTH-27)。
  const conversation = opened(page, partner);
  await expect(conversation.getByText(`@${partner.handle}`, { exact: true })).toBeVisible();
}

// 会話の一覧が示す、会話を開くボタン(CNV-09)。表示名は、文字として示される(AUTH-27)。名前の後ろに、プレゼンスが続くため、
// 名前の先頭の一致で探す。
function listed(page: Page, partner: Person): Locator {
  const identity = `${partner.displayName} @${partner.handle}`.replace(/[\\^$.*+?()[\]{}|]/g, '\\$&');
  return page
    .getByRole('region', { name: '会話の一覧' })
    .getByRole('listitem')
    .getByRole('button', { name: new RegExp(`^${identity}( |$)`) });
}

// 一覧と、開いている会話の、どちらにも、相手のプレゼンスが、操作をしなくても、示されることを確かめる(PRES-05)。
async function expectPresence(page: Page, partner: Person, presence: 'オンライン' | 'オフライン'): Promise<void> {
  const conversation = opened(page, partner);
  await expect(listed(page, partner).getByText(presence, { exact: true })).toBeVisible();
  await expect(conversation.getByText(presence, { exact: true })).toBeVisible();
}

// 開いている会話の部分。解除の操作は、ブロックしている相手の一覧にもあるため、この部分で絞る。
function opened(page: Page, partner: Person): Locator {
  return page.getByRole('region', { name: `${partner.displayName} との会話`, exact: true });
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
  // 申し込みの画面へ移り、ログインの画面へ戻れる(AUTH-23)。
  await alicePage.getByRole('button', { name: 'パスワードの再設定へ' }).click();
  await alicePage.getByRole('button', { name: 'ログインの画面へ' }).click();
  await alicePage.getByRole('button', { name: '登録の申し込みへ' }).click();
  await register(alicePage, request, alice);
  await logIn(alicePage, alice);
  await changeContact(alicePage, request, alice, aliceAfterChange);
  await logOut(alicePage);
  await logIn(alicePage, aliceAfterChange);
  const bobPage = await openApp(browser, 'en-US');
  await switchToJapanese(bobPage, bob);
  await register(bobPage, request, bob);
  await resetSecret(bobPage, request, bobAfterReset);
  await logIn(bobPage, bobAfterReset);

  // 会話のない利用者には、会話がないことが示される(CNV-08)。
  await expect(alicePage.getByText('会話は、まだありません')).toBeVisible();
  await expect(bobPage.getByText('会話は、まだありません')).toBeVisible();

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
  // 双方の一覧に、操作をしなくても、相手が現れる(CNV-10)。
  await expect(listed(bobPage, alice)).toBeVisible();
  await expect(listed(alicePage, bob)).toBeVisible();

  // Bob が、返信する。双方に、同じ順序で示される(MSG-18)。
  await send(bobPage, 'こんばんは');
  const second = [...first, { sender: bob, body: 'こんばんは' }];
  await expectMessages(bobPage, second);
  await expectMessages(alicePage, second);

  // Bob が、アプリを開き直して、一覧から、会話を開く。履歴が示される(CNV-08、CNV-09)。
  await bobPage.reload();
  await listed(bobPage, alice).click();
  await expectMessages(bobPage, second);

  // Bob が、ログアウトし、ログインし直す。Alice の画面に示される、Bob のプレゼンスが、そのたびに変わる(PRES-01、PRES-04)。
  await expectPresence(alicePage, bob, 'オンライン');
  await logOut(bobPage);
  await expectPresence(alicePage, bob, 'オフライン');
  await logIn(bobPage, bobAfterReset);
  await expectPresence(alicePage, bob, 'オンライン');

  // Alice が、Bob をブロックする。ブロックしていることが示され、送信の操作が、止まる(BLK-01、BLK-08)。
  await listed(bobPage, alice).click();
  await expectMessages(bobPage, second);
  const blocking = opened(alicePage, bob).getByText('この相手を、ブロックしています。');
  await opened(alicePage, bob).getByRole('button', { name: 'ブロックする', exact: true }).click();
  await expect(blocking).toBeVisible();
  await expect(alicePage.getByRole('button', { name: '送信', exact: true })).toBeDisabled();

  // Bob の送信は、理由を示さずに拒否され、本文は、残る。どちらの会話にも、加わらない(MSG-23)。
  await send(bobPage, '届かないはずです');
  await expect(opened(bobPage, alice).getByRole('alert')).toHaveText('送信できませんでした');
  await expect(bobPage.getByRole('textbox', { name: '本文' })).toHaveValue('届かないはずです');
  await expectMessages(bobPage, second);
  await expectMessages(alicePage, second);

  // Bob は、Alice を、相手として特定できない(CNV-04)。
  await bobPage.getByLabel('相手の識別名').fill(alice.handle);
  await bobPage.getByRole('button', { name: '会話を開く' }).click();
  await expect(bobPage.getByText('相手が見つかりません', { exact: true })).toBeVisible();

  // Alice が、解除する。Bob が、送信できるようになり、双方に示される(BLK-06)。
  await opened(alicePage, bob).getByRole('button', { name: 'ブロックを解除する', exact: true }).click();
  await expect(blocking).toHaveCount(0);
  await send(bobPage, '解除の後です');
  const third = [...second, { sender: bob, body: '解除の後です' }];
  await expectMessages(bobPage, third);
  await expectMessages(alicePage, third);
});
