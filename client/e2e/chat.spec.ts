import { execFileSync } from 'node:child_process'
import { randomBytes } from 'node:crypto'
import path from 'node:path'

import { expect, test, type Browser, type BrowserContext, type Page } from '@playwright/test'

// E2Eテスト(ADR-006)。「登録とログイン」の仕様「動作検証」の手順のうち、複数の端末にまたがる
// 主要な経路(手順1〜4、7、9)を、互いに状態を共有しない、複数のブラウザのコンテキストで確かめる。
// 動作検証には、代えない。
//
// 「秘密と連絡先」の仕様「動作検証」の手順のうち、再設定と、連絡先の変更の経路を、1つのテストで確かめる(受け入れ基準は、網羅しない。ADR-006)。
// 「プロフィールの編集」の経路を、1つのテストで確かめる(詳細設計 DD-29)。プロフィールの変更の配信と、会話の識別子による指定の
// 操作の、サーバーとクライアントのつなぎを通す。
// 案内の印(#secret-reset=、#contact-change=)と、表示言語を表す値の、サーバーとクライアントの食い違いを検出する。
//
// 既存の3つのテストは、日本語の表示言語で行う(ブラウザの言語の設定を、ja-JP とする)。
// 既定の言語(英語)でない表示言語で、登録を申し込み、届いた案内の言語を確かめることが、表示言語を表す値の、
// サーバーとクライアントの食い違いを検出する、ただ1つの手段である(ADR-024、ADR-027)。
// 最後のテストは、「多言語対応」の仕様「動作検証」の手順のうち、1〜4 と 8 に当たる経路を、英語のブラウザで確かめる。
//
// 案内は、ローカルの開発環境の Mailpit が受け取る(ADR-018)。make db-up で、起動しておく。
// 案内は、Mailpit の API で、宛先を指定して読む。Mailpit は、テストの間で共有されるため、
// 連絡先は、実行のたびに変える。

const repositoryRoot = path.resolve(import.meta.dirname, '../..')

function requireEnv(name: string): string {
  const value = process.env[name]
  if (!value) {
    throw new Error(`${name} が、与えられていません。make e2e で実行してください。`)
  }
  return value
}

const mailpitApi = `http://127.0.0.1:${requireEnv('MAILPIT_UI_PORT')}/api/v1`

// テストごとに、始める前に、保管データを空の状態に戻す。
// サーバーは、利用者とメッセージを、メモリに保持しないため、再起動は要らない。
test.beforeEach(() => {
  execFileSync(
    'docker',
    [
      'compose', 'exec', '-T', 'postgres', 'psql', '-q', '-v', 'ON_ERROR_STOP=1',
      '-U', requireEnv('PGUSER'), '-d', 'chat_e2e',
      '-c', 'TRUNCATE messages, conversations, sessions, signups, secret_resets, contact_changes, users',
    ],
    { cwd: repositoryRoot, stdio: 'pipe' },
  )
})

// テストが開いた、ブラウザのコンテキスト。テストの終わりに閉じる。
// 閉じないと、前のテストの画面が、接続を保ったまま、次のテストの間も残る。
const openContexts: BrowserContext[] = []

test.afterEach(async () => {
  await Promise.all(openContexts.splice(0).map((context) => context.close()))
})

type Account = { contact: string; handle: string; displayName: string; secret: string }

const contactLabel = '連絡先(メールアドレス)'
const secretLabel = '秘密(パスワード)'

/** 実行のたびに異なる連絡先を持つ、利用者を作る。 */
function account(handle: string, displayName: string): Account {
  const suffix = randomBytes(6).toString('hex')
  return {
    contact: `${handle.toLowerCase()}-${suffix}@example.com`,
    handle,
    displayName,
    secret: `${handle} e2e secret ${suffix}`,
  }
}

type Notice = { subject: string; text: string; link: string }

/** 連絡先に届いた、登録を続けるための案内を読み、件名、本文、登録を続けるためのアドレスを返す。 */
async function signupNotice(contact: string): Promise<Notice> {
  let subject = ''
  let text = ''
  let link: string | undefined
  await expect
    .poll(
      async () => {
        const list = await fetch(`${mailpitApi}/search?query=${encodeURIComponent(`to:${contact}`)}`)
        const { messages } = (await list.json()) as { messages: { ID: string }[] }
        // 案内は、1通だけ届く(RL-01)。
        if (messages.length !== 1 || !messages[0]) {
          return messages.length
        }
        const mail = await fetch(`${mailpitApi}/message/${messages[0].ID}`)
        const { Subject, Text } = (await mail.json()) as { Subject: string; Text: string }
        subject = Subject
        text = Text
        link = /https?:\/\/\S+#signup=\S+/.exec(Text)?.[0]
        return 1
      },
      { message: `${contact} に、案内が1通届く` },
    )
    .toBe(1)
  if (!link) {
    throw new Error('案内に、登録を続けるためのアドレスが、ありません')
  }
  return { subject, text, link }
}

/**
 * 互いに状態を共有しない、新しいブラウザを開く。locale は、ブラウザの言語の設定である。
 * 与えなければ、日本語とする(表示言語は、言語の設定から、日本語に決まる)。
 */
async function newBrowser(browser: Browser, locale = 'ja-JP'): Promise<BrowserContext> {
  const context = await browser.newContext({ locale })
  openContexts.push(context)
  return context
}

/** 手順1: 連絡先を入力して、登録を申し込み、届いた案内に従って、登録を完了する。 */
async function register(context: BrowserContext, user: Account): Promise<Page> {
  const requestPage = await context.newPage()
  await requestPage.goto('/')
  await requestPage.getByRole('button', { name: '登録を申し込む' }).click()
  await requestPage.getByLabel(contactLabel).fill(user.contact)
  await requestPage.getByRole('button', { name: '申し込む' }).click()
  await expect(requestPage.getByRole('status')).toHaveText('案内を送りました。届いた案内に従って、登録を続けてください。')

  // 案内は、申し込んだ端末の表示言語(日本語)で届く(ML-15)。
  const notice = await signupNotice(user.contact)
  expect(notice.subject).toBe('登録の確認')
  expect(notice.text).toContain('登録の申し込みを受け付けました。')

  // 案内のアドレスを、申し込んだタブで、そのまま開く。アドレスの # より後だけが変わる移動であり、
  // ブラウザは、ページを読み込み直さない。クライアントが、読み込み直して、登録を続ける画面を示す。
  // 新しいタブで開く経路は、最後のテスト(多言語対応)が通る。
  const page = requestPage
  await page.goto(notice.link)
  await expect(page.getByRole('heading', { name: '登録', exact: true })).toBeVisible()
  // 確認のための資格は、読み取った後、アドレスから除かれている(RL-33)。
  expect(new URL(page.url()).hash).toBe('')

  await page.getByLabel('識別名', { exact: true }).fill(user.handle)
  await page.getByLabel('表示名', { exact: true }).fill(user.displayName)
  await page.getByLabel(secretLabel).fill(user.secret)
  await page.getByRole('button', { name: '登録する' }).click()
  await expect(page.getByRole('status')).toHaveText('登録を完了しました。登録した連絡先と、秘密で、ログインしてください。')
  return page
}

/** 手順2: ログインの画面から、ログインする。 */
async function login(page: Page, user: Account): Promise<void> {
  await page.getByLabel(contactLabel).fill(user.contact)
  await page.getByLabel(secretLabel).fill(user.secret)
  await page.getByRole('button', { name: 'ログイン' }).click()
  await expect(page.getByTestId('current-user')).toHaveText(user.displayName)
}

/** 登録して、ログインした状態の、新しいブラウザを開く。 */
async function registerAndLogin(browser: Browser, user: Account): Promise<{ context: BrowserContext; page: Page }> {
  const context = await newBrowser(browser)
  const page = await register(context, user)
  await login(page, user)
  return { context, page }
}

async function findPeer(page: Page, handle: string): Promise<void> {
  await page.getByLabel('相手の識別名').fill(handle)
  await page.getByRole('button', { name: '探す' }).click()
}

/** 相手を特定して、会話を開く。 */
async function openConversation(page: Page, handle: string, peer: Account): Promise<void> {
  await findPeer(page, handle)
  await expect(page.getByTestId('found-peer')).toContainText(`@${peer.handle}`)
  await page.getByRole('button', { name: '会話を開く' }).click()
  await expect(page.getByRole('region', { name: `${peer.displayName} との会話` })).toBeVisible()
}

async function send(page: Page, body: string): Promise<void> {
  await page.getByRole('textbox', { name: 'メッセージ' }).fill(body)
  await page.getByRole('button', { name: '送信' }).click()
}

/** 完了したメッセージの本文を、示されている順に返す。 */
function bodies(page: Page) {
  return page.getByTestId('message').locator('.message-body')
}

/** ログインを求める画面が示され、会話の内容と、利用者の情報が、示されていないことを確かめる。 */
async function expectLoginScreen(page: Page): Promise<void> {
  await expect(page.getByRole('button', { name: 'ログイン' })).toBeVisible()
  await expect(page.getByTestId('current-user')).toHaveCount(0)
  await expect(page.getByTestId('message')).toHaveCount(0)
  await expect(page.getByRole('textbox', { name: 'メッセージ' })).toHaveCount(0)
}

test('手順1〜4: 登録し、ログインし、相手を特定して、メッセージをやり取りする', async ({ browser }) => {
  const alice = account('Alice_e2e', 'Alice')
  const bob = account('Bob_e2e', 'Bob')

  // 手順1、2: 互いに状態を共有しないブラウザで、登録し、ログインする(RL-01、RL-12)。
  const { page: browser1 } = await registerAndLogin(browser, alice)
  const { page: browser2 } = await registerAndLogin(browser, bob)
  await expect(browser1.getByTestId('current-handle')).toHaveText(`@${alice.handle}`)

  // 手順3: 大文字と小文字を違えて入力しても、相手が登録した通りの識別名と、表示名が示される(RL-24)。
  await openConversation(browser1, 'bob_E2E', bob)
  await expect(browser1.getByTestId('found-peer')).toContainText('Bob')
  await expect(browser1.getByText('メッセージはありません')).toBeVisible()
  await send(browser1, 'こんにちは、Bob')
  await expect(bodies(browser1)).toHaveText(['こんにちは、Bob'])

  // 相手は、会話を開くと、履歴が示される。返信は、双方に、操作なしに届く(RL-41)。
  await openConversation(browser2, alice.handle, alice)
  await expect(bodies(browser2)).toHaveText(['こんにちは、Bob'])
  await send(browser2, 'こんにちは、Alice')
  await expect(bodies(browser2)).toHaveText(['こんにちは、Bob', 'こんにちは、Alice'])
  await expect(bodies(browser1)).toHaveText(['こんにちは、Bob', 'こんにちは、Alice'])

  // 再読み込みの後も、ログインしたままである(RL-21)。会話を開くと、同じ履歴が示される。
  await browser1.reload()
  await expect(browser1.getByTestId('current-user')).toHaveText('Alice')
  await openConversation(browser1, bob.handle, bob)
  await expect(bodies(browser1)).toHaveText(['こんにちは、Bob', 'こんにちは、Alice'])

  // 手順4: 存在しない識別名と、識別名の一部は、見つからないと示される(RL-25)。
  for (const handle of ['nobody_e2e', 'Bob_e2']) {
    await findPeer(browser1, handle)
    await expect(browser1.getByRole('alert')).toHaveText('見つかりませんでした。')
    await expect(browser1.getByTestId('found-peer')).toHaveCount(0)
  }
  // 自分の識別名は、相手にできないと示される(RL-26)。
  await findPeer(browser1, alice.handle.toUpperCase())
  await expect(browser1.getByRole('alert')).toHaveText('自分自身は、相手にできません。')
})

test('手順7: ログアウトすると、同じブラウザの、すべてのタブが、ログインを求める画面になり、メッセージは届かない', async ({ browser }) => {
  const alice = account('Alice_e2e', 'Alice')
  const bob = account('Bob_e2e', 'Bob')
  const { context: context1, page: tab1 } = await registerAndLogin(browser, alice)
  const { page: browser2 } = await registerAndLogin(browser, bob)

  // 同じブラウザで、タブを、もう1つ開く。ログイン状態は、タブが共有する(RL-D4)。
  const tab2 = await context1.newPage()
  await tab2.goto('/')
  await expect(tab2.getByTestId('current-user')).toHaveText('Alice')
  for (const tab of [tab1, tab2]) {
    await openConversation(tab, bob.handle, bob)
  }
  await openConversation(browser2, alice.handle, alice)
  await send(browser2, 'ログアウトの前')
  for (const tab of [tab1, tab2]) {
    await expect(bodies(tab)).toHaveText(['ログアウトの前'])
  }

  // 一方のタブで、ログアウトする。
  await tab1.getByRole('button', { name: 'ログアウト' }).click()

  // どちらのタブにも、操作なしに、ログインを求める画面が示され、会話の内容が示されない(RL-17、RL-19)。
  await expectLoginScreen(tab1)
  await expectLoginScreen(tab2)
  await expect(tab2.getByRole('status')).toHaveText('ログインし直してください(ログイン状態が、無効になりました)。')

  // その後のメッセージは、届かない(RL-18)。送信した側には、示される。
  await send(browser2, 'ログアウトの後')
  await expect(bodies(browser2)).toHaveText(['ログアウトの前', 'ログアウトの後'])
  await expectLoginScreen(tab1)
  await expectLoginScreen(tab2)

  // 再読み込みしても、ログインしていない。
  await tab2.reload()
  await expectLoginScreen(tab2)
})

test('手順9: 別のタブで、別の利用者としてログインし直されたタブは、前の利用者の会話を示し続けない', async ({ browser }) => {
  const alice = account('Alice_e2e', 'Alice')
  const bob = account('Bob_e2e', 'Bob')
  const carol = account('Carol_e2e', 'Carol')
  const { context: context1, page: tab1 } = await registerAndLogin(browser, alice)
  const { page: browser2 } = await registerAndLogin(browser, bob)
  const carolContext = await newBrowser(browser)
  await (await register(carolContext, carol)).close()

  const tab2 = await context1.newPage()
  await tab2.goto('/')
  for (const tab of [tab1, tab2]) {
    await openConversation(tab, bob.handle, bob)
  }
  await send(tab1, 'alice から bob へ')
  await expect(bodies(tab2)).toHaveText(['alice から bob へ'])
  await tab2.getByRole('textbox', { name: 'メッセージ' }).fill('alice として、入力中の本文')

  // 一方のタブで、ログアウトし、carol としてログインする。
  await tab1.getByRole('button', { name: 'ログアウト' }).click()
  await login(tab1, carol)

  // もう一方のタブは、alice の会話を示し続けない。alice を示したまま、送信できない(RL-20)。
  await expectLoginScreen(tab2)
  await expect(tab2.getByText('alice から bob へ')).toHaveCount(0)

  // carol としてのタブには、alice と bob の会話は、示されない。bob から carol へのメッセージは、届く。
  await openConversation(tab1, bob.handle, bob)
  await expect(tab1.getByText('メッセージはありません')).toBeVisible()
  await openConversation(browser2, carol.handle, carol)
  await send(browser2, 'bob から carol へ')
  await expect(bodies(tab1)).toHaveText(['bob から carol へ'])

  // もう一方のタブを再読み込みすると、ブラウザが保つログイン状態(carol)で、開く。
  await tab2.reload()
  await expect(tab2.getByTestId('current-user')).toHaveText('Carol')
})

test('多言語対応 手順1〜4、8: 英語のブラウザで、英語の案内から登録を続け、途中で日本語を選んで、登録を完了する', async ({ browser }) => {
  const dave = account('Dave_e2e', 'Dave')
  const context = await newBrowser(browser, 'en-US')

  // 手順1: 言語の設定が英語のブラウザでは、英語で示される(ML-01)。選択肢は、2つとも、その言語自身の名前で示される(ML-02)。
  const tab1 = await context.newPage()
  await tab1.goto('/')
  await expect(tab1.getByRole('heading', { name: 'Log in' })).toBeVisible()
  await expect(tab1.locator('html')).toHaveAttribute('lang', 'en')
  const switcher = tab1.getByRole('group', { name: 'Display language' })
  await expect(switcher.getByRole('button')).toHaveText(['日本語', 'English'])
  await expect(switcher.getByRole('button', { name: 'English' })).toHaveAttribute('aria-pressed', 'true')

  // 手順3: 登録を申し込むと、英語の件名と本文の案内が届く(ML-15)。
  await tab1.getByRole('button', { name: 'Request sign-up' }).click()
  await tab1.getByLabel('Email address').fill(dave.contact)
  await tab1.getByRole('button', { name: 'Send request' }).click()
  await expect(tab1.getByRole('status')).toHaveText('We sent you an email. Follow the instructions in it to continue signing up.')
  const notice = await signupNotice(dave.contact)
  expect(notice.subject).toBe('Confirm your sign-up')
  expect(notice.text).toContain('We received your sign-up request.')

  // 手順4: 案内のアドレスを、同じブラウザの、別のタブで開くと、英語で示される(ML-08)。
  const tab2 = await context.newPage()
  await tab2.goto(notice.link)
  await expect(tab2.getByRole('heading', { name: 'Sign up', exact: true })).toBeVisible()
  await tab2.getByLabel('Handle', { exact: true }).fill(dave.handle)
  await tab2.getByLabel('Display name', { exact: true }).fill(dave.displayName)

  // 日本語を選ぶと、再読み込みなしに、日本語になる。入力は、保たれる(ML-02、ML-04)。
  await tab2.getByRole('button', { name: '日本語' }).click()
  await expect(tab2.getByRole('heading', { name: '登録', exact: true })).toBeVisible()
  await expect(tab2.locator('html')).toHaveAttribute('lang', 'ja')
  await expect(tab2.getByLabel('識別名', { exact: true })).toHaveValue(dave.handle)
  await expect(tab2.getByLabel('表示名', { exact: true })).toHaveValue(dave.displayName)

  // 同じ案内のまま、登録を完了できる(ML-19)。
  await tab2.getByLabel(secretLabel).fill(dave.secret)
  await tab2.getByRole('button', { name: '登録する' }).click()
  await expect(tab2.getByRole('status')).toHaveText('登録を完了しました。登録した連絡先と、秘密で、ログインしてください。')

  // 手順8: 既に開いていたタブは、英語のまま、操作を続けられる。再読み込みすると、日本語になる(ML-05、ML-03)。
  await expect(tab1.getByRole('heading', { name: 'Request sign-up' })).toBeVisible()
  await tab1.getByRole('button', { name: 'Go to login' }).click()
  await expect(tab1.getByRole('heading', { name: 'Log in' })).toBeVisible()
  await tab1.reload()
  await expect(tab1.getByRole('heading', { name: 'ログイン' })).toBeVisible()
  await expect(tab1.getByRole('group', { name: '表示言語' }).getByRole('button', { name: '日本語' })).toHaveAttribute('aria-pressed', 'true')

  // 登録した利用者として、ログインできる。
  await login(tab1, dave)
})

test('会話の一覧と履歴: 一覧に操作なしに現れた会話を、一覧から開き、遡ると、読んでいた位置が保たれる', async ({ browser }) => {
  const alice = account('Alice_e2e', 'Alice')
  const bob = account('Bob_e2e', 'Bob')
  const { page: browser1 } = await registerAndLogin(browser, alice)
  const { page: browser2 } = await registerAndLogin(browser, bob)

  // bob の一覧には、会話がない(CH-01)。
  const bobList = browser2.getByRole('navigation', { name: '会話の一覧' })
  await expect(bobList.getByText('会話はありません')).toBeVisible()

  // alice が、bob を特定して、51通を送る。
  await openConversation(browser1, bob.handle, bob)
  for (let i = 1; i <= 51; i++) {
    await send(browser1, `e2e ${String(i).padStart(3, '0')}`)
    await expect(bodies(browser1)).toHaveCount(i)
  }

  // bob の一覧に、操作なしに、alice との会話が現れる(CH-03、CH-04)。
  const entry = bobList.getByTestId('conversation-entry')
  await expect(entry).toHaveCount(1)
  await expect(entry).toContainText(`Alice@${alice.handle}`)

  // 識別名を入力せずに、一覧から開くと、新しい50件が示される(CH-02、CH-10)。
  await entry.click()
  await expect(entry).toHaveAttribute('aria-current', 'true')
  const conversation = browser2.getByRole('region', { name: 'Alice との会話' })
  await expect(bodies(browser2)).toHaveCount(50)
  await expect(bodies(browser2).first()).toHaveText('e2e 002')
  await expect(bodies(browser2).last()).toHaveText('e2e 051')

  // 遡る手段が見えたまま、表示の位置を、先頭から少し送っておく(表示の位置が、先頭でない場合。CH-12)。
  const scroll = conversation.locator('.conversation-scroll')
  await scroll.evaluate((element) => {
    element.scrollTop = 0
  })
  const older = conversation.getByRole('button', { name: 'より古いメッセージを取得する' })
  await expect(older).toBeVisible()
  await scroll.evaluate((element) => {
    element.scrollTop = 20
  })
  const reading = bodies(browser2).filter({ hasText: 'e2e 003' })
  const before = await reading.boundingBox()

  // 遡ると、51件が示され、それより古いメッセージがないことが示される。
  await older.click()
  await expect(bodies(browser2)).toHaveCount(51)
  await expect(bodies(browser2).first()).toHaveText('e2e 001')
  await expect(conversation.getByText('これより古いメッセージはありません')).toBeVisible()

  // 遡る前に見えていたメッセージは、表示の範囲に留まる(CH-12)。
  const after = await reading.boundingBox()
  const area = await scroll.boundingBox()
  if (!before || !after || !area) {
    throw new Error('表示の位置を、測れない')
  }
  expect(Math.abs(after.y - before.y)).toBeLessThan(40)
  expect(after.y).toBeGreaterThanOrEqual(area.y)
  expect(after.y + after.height).toBeLessThanOrEqual(area.y + area.height)

  // 再読み込みすると、一覧に、同じ会話が示される(配信から作った項目と、一覧の応答の項目が、食い違わない。ADR-032)。
  const shown = await entry.textContent()
  await browser2.reload()
  await expect(browser2.getByTestId('current-user')).toHaveText('Bob')
  await expect(bobList.getByTestId('conversation-entry')).toHaveText(shown ?? '')
})

test('切断からの復帰: タブをオフラインにすると、切断の表示が示され、戻すと、切断中のメッセージが、操作なしに示される', async ({ browser }) => {
  // ADR-037 の手段(開発者ツールが使う命令で、タブをオフラインにする)で、接続を、閉じずに途絶えさせる。
  // 検知(25秒。ADR-034)を待つため、この経路は、25秒以上かかる。
  const alice = account('Alice_e2e', 'Alice')
  const bob = account('Bob_e2e', 'Bob')
  // bob が先に接続する。alice の検知を待つ間に、bob の接続が、判定する時間より長く、保たれているようにする(下の、接続の数の確認のためである)。
  const { page: browser2 } = await registerAndLogin(browser, bob)
  const bobSockets: string[] = []
  browser2.on('websocket', (socket) => bobSockets.push(socket.url()))
  const { context: context1, page: browser1 } = await registerAndLogin(browser, alice)
  await openConversation(browser1, bob.handle, bob)
  await openConversation(browser2, alice.handle, alice)
  await send(browser2, '切断の前')
  await expect(bodies(browser1)).toHaveText(['切断の前'])

  const disconnected = browser1.getByText('接続が切れています。再接続を試みています…')
  const devtools = await context1.newCDPSession(browser1)
  await devtools.send('Network.enable')
  const setOffline = (offline: boolean) =>
    devtools.send('Network.emulateNetworkConditions', { offline, latency: 0, downloadThroughput: -1, uploadThroughput: -1 })

  // alice のタブを、オフラインにする。閉じたことは、通知されない。検知の時間の後に、切断の表示が示される(RC-02)。
  await setOffline(true)
  await expect(disconnected).toBeVisible({ timeout: 40_000 })

  // 切断中に、bob が送信する。alice には、示されない。
  await send(browser2, '切断中 1')
  await send(browser2, '切断中 2')
  await expect(bodies(browser2)).toHaveText(['切断の前', '切断中 1', '切断中 2'])
  await expect(bodies(browser1)).toHaveText(['切断の前'])

  // オフラインを解くと、操作なしに、切断中のメッセージが、順序の通りに示され、切断の表示が消える(RC-05、RC-08)。
  await setOffline(false)
  await expect(bodies(browser1)).toHaveText(['切断の前', '切断中 1', '切断中 2'], { timeout: 60_000 })
  await expect(disconnected).toHaveCount(0)

  // 続けて、bob が送信すると、alice に、操作なしに示される(再接続した接続への配信)。
  await send(browser2, '復帰の後')
  await expect(bodies(browser1)).toHaveText(['切断の前', '切断中 1', '切断中 2', '復帰の後'])

  // bob のタブは、接続を保っており、確立し直していない(保たれた接続を、途絶えたと判定しない。RC-02。サーバーの間隔が、クライアントの、判定する時間より長い食い違いを、検出する。ADR-034)。
  await expect(browser2.getByText('接続が切れています。再接続を試みています…')).toHaveCount(0)
  expect(bobSockets).toEqual([])
})

test('プレゼンス: 会話が成立すると、双方に相手のプレゼンスが示され、ログアウトとログインで、操作なしに変わる', async ({ browser }) => {
  // 時間を待たない経路だけを通る(猶予と、途絶えた接続の検知は、サーバーの振る舞いのテストが確かめる。ADR-042)。
  const alice = account('Alice_e2e', 'Alice')
  const bob = account('Bob_e2e', 'Bob')
  const { page: browser1 } = await registerAndLogin(browser, alice)
  const { page: browser2 } = await registerAndLogin(browser, bob)
  const aliceList = browser1.getByRole('navigation', { name: '会話の一覧' })
  const bobList = browser2.getByRole('navigation', { name: '会話の一覧' })
  const presenceIn = (page: Page) => page.getByRole('region').filter({ has: page.getByTestId('conversation-peer') }).getByTestId('presence')

  // 相手を特定して、会話を開いただけでは、どちらにも、示されない(PS-08)。
  await openConversation(browser1, bob.handle, bob)
  await expect(browser1.getByTestId('presence')).toHaveCount(0)
  await expect(browser2.getByTestId('presence')).toHaveCount(0)

  // alice が送信すると、alice の、一覧と会話に、bob の一覧に、オンラインと示される(PS-01、PS-07、PS-08)。
  await send(browser1, 'はじめまして')
  await expect(aliceList.getByTestId('presence')).toHaveText('オンライン')
  await expect(presenceIn(browser1)).toHaveText('オンライン')
  await expect(bobList.getByTestId('presence')).toHaveText('オンライン')

  // bob が、一覧から会話を開くと、会話の中にも示される。
  await bobList.getByTestId('conversation-entry').click()
  await expect(presenceIn(browser2)).toHaveText('オンライン')

  // bob がログアウトすると、alice に、操作なしに、オフラインと示される(PS-02)。
  await browser2.getByRole('button', { name: 'ログアウト' }).click()
  await expectLoginScreen(browser2)
  await expect(aliceList.getByTestId('presence')).toHaveText('オフライン')
  await expect(presenceIn(browser1)).toHaveText('オフライン')

  // bob が、ログインし直すと、オンラインと示される(PS-01)。
  await login(browser2, bob)
  await expect(aliceList.getByTestId('presence')).toHaveText('オンライン')

  // alice が、再読み込みすると、一覧に、オンラインと示される(知らせの一覧。ADR-040)。
  await browser1.reload()
  await expect(browser1.getByTestId('current-user')).toHaveText('Alice')
  await expect(aliceList.getByTestId('presence')).toHaveText('オンライン')
})

/**
 * 連絡先に届いた案内のうち、アドレスに、印 marker を持つ、最も新しいものを読む(再設定と、登録の案内が、同じ宛先に
 * 届くことがある)。count は、印を持つ案内が、届いているはずの数である。
 */
async function latestNoticeWith(contact: string, marker: string, count: number): Promise<Notice> {
  let found: Notice | undefined
  const pattern = new RegExp(`https?://\\S+${marker}\\S+`)
  await expect
    .poll(
      async () => {
        const list = await fetch(`${mailpitApi}/search?query=${encodeURIComponent(`to:${contact}`)}`)
        const { messages } = (await list.json()) as { messages: { ID: string }[] }
        const notices: Notice[] = []
        // Mailpit は、新しい順に返す。
        for (const item of messages) {
          const mail = await fetch(`${mailpitApi}/message/${item.ID}`)
          const { Subject, Text } = (await mail.json()) as { Subject: string; Text: string }
          const link = pattern.exec(Text)?.[0]
          if (link) {
            notices.push({ subject: Subject, text: Text, link })
          }
        }
        found = notices[0]
        return notices.length
      },
      { message: `${contact} に、${marker} の案内が ${count} 通届く` },
    )
    .toBe(count)
  if (!found) {
    throw new Error(`案内に、${marker} のアドレスが、ありません`)
  }
  return found
}

test('秘密と連絡先: 再設定すると、他のブラウザが、ログインを求める画面に切り替わる。連絡先を、案内による確認を経て変える', async ({ browser }) => {
  const alice = account('Alice_sc', 'Alice')
  const { page: browser1 } = await registerAndLogin(browser, alice)
  const context2 = await newBrowser(browser)
  const browser2 = await context2.newPage()
  await browser2.goto('/')
  await login(browser2, alice)

  // 再設定(SC-01、SC-07): browser1 で、ログアウトし、再設定を申し込み、届いた案内から、新しい秘密を決める。
  await browser1.getByRole('button', { name: 'ログアウト' }).click()
  await browser1.getByRole('button', { name: '秘密(パスワード)を忘れた場合' }).click()
  await browser1.getByLabel(contactLabel).fill(alice.contact)
  await browser1.getByRole('button', { name: '申し込む' }).click()
  await expect(browser1.getByRole('status')).toHaveText('案内を送りました。届いた案内に従って、再設定を続けてください。')
  const reset = await latestNoticeWith(alice.contact, '#secret-reset=', 1)
  expect(reset.subject).toBe('秘密(パスワード)の再設定')

  await browser1.goto(reset.link)
  await expect(browser1.getByRole('heading', { name: '新しい秘密(パスワード)の設定' })).toBeVisible()
  expect(new URL(browser1.url()).hash).toBe('')
  const newSecret = `${alice.secret} reset`
  await browser1.getByLabel('新しい秘密(パスワード)').fill(newSecret)
  await browser1.getByRole('button', { name: '再設定する' }).click()
  await expect(browser1.getByRole('status')).toHaveText('再設定を完了しました。新しい秘密で、ログインしてください。')

  // browser2 は、操作なしに、ログインを求める画面に切り替わる。
  await expectLoginScreen(browser2)

  // 新しい秘密でログインし、連絡先の変更を申し込む(SC-15)。
  await login(browser1, { ...alice, secret: newSecret })
  await browser1.getByRole('button', { name: 'アカウント' }).click()
  await expect(browser1.getByTestId('own-contact')).toHaveText(alice.contact)
  const changeSection = browser1.locator('section', { has: browser1.getByRole('heading', { name: '連絡先(メールアドレス)の変更' }) })
  const newContact = `new-${alice.contact}`
  await changeSection.getByLabel('現在の秘密(パスワード)').fill(newSecret)
  await changeSection.getByLabel('新しい連絡先(メールアドレス)').fill(newContact)
  await changeSection.getByRole('button', { name: '申し込む' }).click()
  await expect(changeSection.getByRole('status')).toHaveText('案内を送りました。新しい連絡先に届いた案内に従って、変更を完了してください。')
  const change = await latestNoticeWith(newContact, '#contact-change=', 1)
  expect(change.subject).toBe('連絡先(メールアドレス)の変更の確認')

  // 案内から開き、確認を完了すると、新しい連絡先が示される(SC-16、SC-23)。
  await browser1.goto(change.link)
  await expect(browser1.getByRole('heading', { name: '連絡先(メールアドレス)の変更の確認' })).toBeVisible()
  await browser1.getByRole('button', { name: '変更を完了する' }).click()
  await expect(browser1.getByText('連絡先を変更しました。')).toBeVisible()
  await expect(browser1.getByTestId('own-contact')).toHaveText(newContact)

  // 新しい連絡先で、ログインできる。
  await browser1.getByRole('button', { name: 'ログアウト' }).click()
  await expectLoginScreen(browser1)
  await login(browser1, { ...alice, contact: newContact, secret: newSecret })
})

test('プロフィールの編集: 識別名と表示名を変えると、相手の画面が、操作なしに改まり、会話は続く', async ({ browser }) => {
  const alice = account('Alice_pf', 'Alice')
  const bob = account('Bob_pf', 'Bob')
  const { page: browser1 } = await registerAndLogin(browser, alice)
  const { page: browser2 } = await registerAndLogin(browser, bob)
  const bobList = browser2.getByRole('navigation', { name: '会話の一覧' })

  // 会話を成立させ、双方が、その会話を開く。
  await openConversation(browser1, bob.handle, bob)
  await send(browser1, 'はじめまして')
  await bobList.getByTestId('conversation-entry').click()
  await expect(browser2.getByRole('region', { name: 'Alice との会話' })).toBeVisible()
  await expect(bodies(browser2)).toHaveText(['はじめまして'])

  // alice が、アカウントの画面で、識別名と表示名を書き換えて保存する(PF-01)。
  await browser1.getByRole('button', { name: 'アカウント' }).click()
  const profileSection = browser1.locator('section', { has: browser1.getByRole('heading', { name: 'プロフィール' }) })
  await expect(profileSection.getByLabel('識別名', { exact: true })).toHaveValue(alice.handle)
  await profileSection.getByLabel('識別名', { exact: true }).fill('Alice_new')
  await profileSection.getByLabel('表示名', { exact: true }).fill('Alice Renamed')
  await profileSection.getByRole('button', { name: '保存する' }).click()
  await expect(profileSection.getByRole('status')).toHaveText('プロフィールを保存しました。')
  await expect(browser1.getByTestId('current-user')).toHaveText('Alice Renamed')

  // bob の画面で、操作なしに、一覧と会話の、alice の表示と、alice のメッセージの送信者の表示名が改まる(PF-09)。
  await expect(bobList.getByTestId('conversation-entry')).toContainText('Alice Renamed')
  await expect(bobList.getByTestId('conversation-entry')).toContainText('@Alice_new')
  await expect(browser2.getByRole('region', { name: 'Alice Renamed との会話' })).toBeVisible()
  await expect(browser2.getByTestId('conversation-peer')).toContainText('@Alice_new')
  await expect(browser2.getByTestId('message').locator('.message-sender')).toHaveText(['Alice Renamed'])

  // bob が送信すると、alice に届く(会話の識別子による指定。PF-13)。
  await send(browser2, 'こんにちは')
  await browser1.getByRole('navigation', { name: '会話の一覧' }).getByTestId('conversation-entry').click()
  await expect(bodies(browser1)).toHaveText(['はじめまして', 'こんにちは'])

  // alice の以前の識別名を、bob が入力すると、見つからないと示される(PF-07)。
  await findPeer(browser2, alice.handle)
  await expect(browser2.getByText('見つかりませんでした。')).toBeVisible()
})
