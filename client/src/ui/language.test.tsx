// @vitest-environment jsdom
import { cleanup, fireEvent, screen, within } from '@testing-library/react'
import { afterEach, describe, expect, it } from 'vitest'

import type { DisplayLanguage, EntryCredential, Profile } from '../application/model'
import { FakeDisplayLanguageStore, alice, bob, foundPeer, message, sessionOf } from '../application/testPorts'
import { formatDateTime } from './dateTime'
import { displayLanguages, happen, renderApp, textsOf } from './testSupport'
import type { AppContext } from './testSupport'

// 表示言語に関する、画面のテスト。両方の表示言語で確かめる。
// 要素は、表示言語の文(文言の一式から引いたもの)と、表示言語に依らない印(役割、data-testid)で探す。

afterEach(cleanup)

const otherOf = (language: DisplayLanguage): DisplayLanguage => (language === 'ja' ? 'en' : 'ja')

function render(language: DisplayLanguage, signupCredential: string | EntryCredential | null = null): AppContext {
  return renderApp(signupCredential, { preferred: [language] })
}

/** 表示言語を選ぶ部品の、ボタンを押す。名前は、表示言語に依らない。 */
function selectLanguage(language: DisplayLanguage): void {
  fireEvent.click(screen.getByRole('button', { name: language === 'ja' ? '日本語' : 'English' }))
}

function fill(label: string, value: string): void {
  fireEvent.change(screen.getByLabelText(label), { target: { value } })
}

function input(label: string): HTMLInputElement {
  return screen.getByLabelText<HTMLInputElement>(label)
}

async function atLogin(context: AppContext): Promise<void> {
  await happen(() => context.auth.sessionCalls[0]?.resolve({ kind: 'signedOut' }))
}

async function signedIn(context: AppContext, user: Profile = alice): Promise<void> {
  await happen(() => context.auth.sessionCalls[0]?.resolve({ kind: 'signedIn', session: sessionOf(user) }))
  await happen(() => context.realtime.latest.ready([], user))
}

/** alice として、bob との会話を開き、履歴を取得し終えた状態にする。 */
async function openConversation(context: AppContext, history = [message(1, bob, 'hello')], peer: Profile = bob): Promise<void> {
  await signedIn(context)
  await happen(() => context.app.findPeer(peer.handle))
  await happen(() => context.api.peerCalls.at(-1)?.resolve(foundPeer(peer)))
  await happen(() => context.app.openFoundPeer())
  await happen(() => context.api.historyCalls.at(-1)?.resolve({ kind: 'loaded', messages: history, hasOlder: false, conversation: null }))
}

/** 選択肢が、2つとも、その言語自身の名前で示され、端末の表示言語が、押された状態であることを確かめる。 */
function expectSwitcher(language: DisplayLanguage): void {
  const group = screen.getByRole('group', { name: textsOf(language)('language.label') })
  const buttons = within(group).getAllByRole('button')
  expect(buttons.map((b) => b.textContent)).toEqual(['日本語', 'English'])
  expect(buttons.map((b) => b.getAttribute('lang'))).toEqual(['ja', 'en'])
  expect(buttons.map((b) => b.getAttribute('aria-pressed'))).toEqual([String(language === 'ja'), String(language === 'en')])
  // 画面に、1箇所だけ置く。
  expect(screen.getAllByRole('group')).toHaveLength(1)
}

describe.each(displayLanguages)('表示言語を選ぶ(UC-36。最初の表示言語 %s)', (language) => {
  const other = otherOf(language)
  const t = textsOf(language)
  const o = textsOf(other)

  it('ML-02: すべての画面から、表示言語を選べる。選択肢の名前は、表示言語に依らない', async () => {
    // ログイン状態を確かめている間。
    const checking = render(language)
    expect(screen.getByRole('status').textContent).toBe(t('app.checkingSession'))
    expectSwitcher(language)
    selectLanguage(other)
    expect(screen.getByRole('status').textContent).toBe(o('app.checkingSession'))
    expectSwitcher(other)

    // 確かめられなかったとき。読めない言語で示された人も、選び直せる。
    await happen(() => checking.auth.sessionCalls[0]?.resolve({ kind: 'failed' }))
    expect(screen.getByRole('alert').textContent).toBe(o('app.error.failed'))
    selectLanguage(language)
    expect(screen.getByRole('alert').textContent).toBe(t('app.error.failed'))
    expect(screen.getByRole('button', { name: t('app.retrySessionCheck') })).toBeTruthy()
    expectSwitcher(language)
    cleanup()

    // ログイン、登録の申し込み。
    const signedOut = render(language)
    await atLogin(signedOut)
    expect(screen.getByRole('heading').textContent).toBe(t('login.title'))
    expectSwitcher(language)
    fireEvent.click(screen.getByRole('button', { name: t('login.toSignupRequest') }))
    expect(screen.getByRole('heading').textContent).toBe(t('signupRequest.title'))
    expectSwitcher(language)
    selectLanguage(other)
    expect(screen.getByRole('heading').textContent).toBe(o('signupRequest.title'))
    expect(screen.getByText(o('signupRequest.lead'))).toBeTruthy()
    expect(screen.getByText(o('field.contact.rule'))).toBeTruthy()
    expectSwitcher(other)
    cleanup()

    // 登録を続ける画面。
    render(language, 'signup-credential')
    expect(screen.getByRole('heading').textContent).toBe(t('signupComplete.title'))
    expectSwitcher(language)
    selectLanguage(other)
    expect(screen.getByRole('heading').textContent).toBe(o('signupComplete.title'))
    expect(screen.getByLabelText(o('field.handle.label'))).toBeTruthy()
    expectSwitcher(other)
    cleanup()

    // ログイン中の画面。
    const chat = render(language)
    await signedIn(chat)
    expect(screen.getByText(t('header.signedInAs'))).toBeTruthy()
    expect(screen.getByText(t('app.noConversation'))).toBeTruthy()
    expectSwitcher(language)
    selectLanguage(other)
    expect(screen.getByText(o('header.signedInAs'))).toBeTruthy()
    expect(screen.getByRole('button', { name: o('header.logout') })).toBeTruthy()
    expect(screen.getByRole('navigation', { name: o('peerFinder.label') })).toBeTruthy()
    expect(screen.getByText(o('app.noConversation'))).toBeTruthy()
    expectSwitcher(other)
  })

  it('ML-02: 選ぶと、その時点で示している、エラーと、知らせの表示も、選んだ表示言語になる(ログイン)', async () => {
    const context = render(language)
    await atLogin(context)
    fill(t('field.contact.label'), 'alice@example.com')
    fill(t('field.secret.label'), 'wrong passphrase')
    fireEvent.click(screen.getByRole('button', { name: t('login.submit') }))
    await happen(() => context.auth.loginCalls[0]?.resolve({ kind: 'rejected', code: 'login_failed', fields: [] }))
    expect(screen.getByRole('alert').textContent).toBe(t('login.error.loginFailed'))

    selectLanguage(other)

    expect(screen.getByRole('alert').textContent).toBe(o('login.error.loginFailed'))
    expect(screen.queryByText(t('login.error.loginFailed'))).toBeNull()
    // ML-04: 入力は、保たれる。
    expect(input(o('field.contact.label')).value).toBe('alice@example.com')
    expect(input(o('field.secret.label')).value).toBe('wrong passphrase')
  })

  it('ML-02: 知らせの表示も、選んだ表示言語になる(登録の申し込み、ログインし直し)', async () => {
    const context = render(language)
    await atLogin(context)
    fireEvent.click(screen.getByRole('button', { name: t('login.toSignupRequest') }))
    fill(t('field.contact.label'), 'dave@example.com')
    fireEvent.click(screen.getByRole('button', { name: t('signupRequest.submit') }))
    // C-22: 申し込みには、その時点の表示言語が添えられる。
    expect(context.auth.signupCalls[0]?.request).toEqual({ contact: 'dave@example.com', displayLanguage: language })
    await happen(() => context.auth.signupCalls[0]?.resolve({ kind: 'completed' }))
    expect(screen.getByRole('status').textContent).toBe(t('notice.signupRequested'))

    selectLanguage(other)
    expect(screen.getByRole('status').textContent).toBe(o('notice.signupRequested'))

    // 選び直した後の申し込みには、選び直した言語が添えられる。
    fireEvent.click(screen.getByRole('button', { name: o('signupRequest.submit') }))
    expect(context.auth.signupCalls[1]?.request).toEqual({ contact: 'dave@example.com', displayLanguage: other })
  })

  it('ML-02、ML-04、ML-14: 会話の文言、送信の状態、拒否、日時の表記が、選んだ表示言語になる。会話と入力は、保たれる', async () => {
    const received = message(1, bob, 'hello')
    const context = render(language)
    await openConversation(context, [received])
    const sentAt = new Date(received.sentAt)
    const time = (): HTMLTimeElement => screen.getByTestId('message').querySelector('time') as HTMLTimeElement

    // 送信できなかったメッセージと、送信中のメッセージ、拒否された送信を作る。
    await happen(() => {
      context.app.setDraft('failed body')
      context.app.send()
    })
    await happen(() => context.api.sendCalls[0]?.resolve({ kind: 'failed' }))
    await happen(() => {
      context.app.setDraft('sending body')
      context.app.send()
    })
    await happen(() => {
      context.app.setDraft('rejected body')
      context.app.send()
    })
    await happen(() => context.api.sendCalls[2]?.resolve({ kind: 'rejected', code: 'invalid_body' }))
    fireEvent.change(screen.getByRole('textbox', { name: t('composer.label') }), { target: { value: 'typing now' } })
    fill(t('peerFinder.handleLabel'), 'carol')

    const expectIn = (lang: DisplayLanguage): void => {
      const x = textsOf(lang)
      expect(screen.getByRole('region', { name: x('conversation.label', { name: 'Bob' }) })).toBeTruthy()
      expect(screen.getByRole('list', { name: x('conversation.messagesLabel') })).toBeTruthy()
      expect(time().textContent).toBe(formatDateTime(lang, sentAt))
      const [failed, sending] = screen.getAllByTestId('outgoing')
      expect(failed?.textContent).toContain(x('message.error.failed'))
      expect(within(failed as HTMLElement).getByRole('button', { name: x('message.resend') })).toBeTruthy()
      expect(sending?.textContent).toContain(x('message.sending'))
      expect(screen.getByText(x('composer.error.invalidBody'))).toBeTruthy()
      expect(screen.getByRole('button', { name: x('composer.submit') })).toBeTruthy()
      expect(screen.getByRole('button', { name: x('peerFinder.open') }).getAttribute('aria-pressed')).toBe('true')
      const composer = screen.getByRole<HTMLTextAreaElement>('textbox', { name: x('composer.label') })
      expect(composer.getAttribute('placeholder')).toBe(x('composer.placeholder'))
      // ML-04: 入力中の本文、相手の識別名の入力、開いている会話、特定の結果は、保たれる。
      expect(composer.value).toBe('typing now')
      expect(input(x('peerFinder.handleLabel')).value).toBe('carol')
      expect(screen.getByTestId('conversation-peer').textContent).toBe('Bob@bob')
      expect(screen.getByTestId('found-peer').textContent).toContain('Bob@bob')
      expect(screen.getByTestId('message').querySelector('.message-body')?.textContent).toBe('hello')
      expect(screen.getAllByTestId('outgoing').map((e) => e.querySelector('.message-body')?.textContent)).toEqual(['failed body', 'sending body'])
    }

    expectIn(language)
    const composerBefore = screen.getByRole('textbox', { name: t('composer.label') })
    const timeBefore = time()
    const dateTimeBefore = timeBefore.getAttribute('datetime')

    selectLanguage(other)

    expectIn(other)
    // ML-14: 表記は変わり、指す時刻(機械が読むための日時)は、変わらない。
    expect(formatDateTime(other, sentAt)).not.toBe(formatDateTime(language, sentAt))
    expect(time().getAttribute('datetime')).toBe(dateTimeBefore)
    expect(dateTimeBefore).toBe(received.sentAt)
    // ML-04: 部品は、作り直されない(同じ要素のままである)。
    expect(screen.getByRole('textbox', { name: o('composer.label') })).toBe(composerBefore)
    expect(time()).toBe(timeBefore)
    // 接続と、取得は、やり直さない。
    expect(context.realtime.connections).toHaveLength(1)
    expect(context.api.historyCalls).toHaveLength(1)

    // 選んだ後も、操作を続けられる(送信中のメッセージの完了が、届く)。
    await happen(() => context.api.sendCalls[1]?.resolve({ kind: 'completed', message: message(2, alice, 'sending body') }))
    expect(screen.getAllByTestId('message')).toHaveLength(2)
    selectLanguage(language)
    expectSwitcher(language)
  })

  it('ML-04、ML-19: 登録を続ける画面で、入力の後に選んでも、入力は保たれ、同じ案内のまま、登録を完了できる', async () => {
    const context = render(language, 'signup-credential')
    fill(t('field.handle.label'), 'Dave_01')
    fill(t('field.displayName.label'), 'Dave D')
    const handleBefore = input(t('field.handle.label'))

    selectLanguage(other)

    expect(screen.getByRole('heading').textContent).toBe(o('signupComplete.title'))
    expect(input(o('field.handle.label'))).toBe(handleBefore)
    expect(input(o('field.handle.label')).value).toBe('Dave_01')
    expect(input(o('field.displayName.label')).value).toBe('Dave D')
    for (const field of ['handle', 'displayName', 'secret'] as const) {
      expect(screen.getByText(o(`field.${field}.rule`))).toBeTruthy()
    }

    fill(o('field.secret.label'), 'dave passphrase for tests')
    fireEvent.click(screen.getByRole('button', { name: o('signupComplete.submit') }))
    expect(context.auth.completeCalls[0]?.request).toEqual({
      credential: 'signup-credential',
      handle: 'Dave_01',
      displayName: 'Dave D',
      secret: 'dave passphrase for tests',
    })
    // 結果を待つ間に選び直しても、結果は、示される。
    selectLanguage(language)
    await happen(() => context.auth.completeCalls[0]?.resolve({ kind: 'completed' }))
    expect(screen.getByRole('heading').textContent).toBe(t('login.title'))
    expect(screen.getByRole('status').textContent).toBe(t('notice.signupCompleted'))
  })

  it('SC-27、ML-04: 再設定を続ける画面で、入力の後に選んでも、入力は保たれ、同じ案内のまま、完了できる', async () => {
    const context = render(language, { kind: 'secretReset', credential: 'reset-credential' })
    fill(t('field.newSecret.label'), 'new passphrase for tests')
    const before = input(t('field.newSecret.label'))

    selectLanguage(other)

    expect(screen.getByRole('heading').textContent).toBe(o('secretResetComplete.title'))
    expect(input(o('field.newSecret.label'))).toBe(before)
    expect(input(o('field.newSecret.label')).value).toBe('new passphrase for tests')
    fireEvent.click(screen.getByRole('button', { name: o('secretResetComplete.submit') }))
    expect(context.auth.resetCompleteCalls[0]?.request).toEqual({ credential: 'reset-credential', secret: 'new passphrase for tests' })
  })

  it('SC-27、ML-04、C-22: アカウントの画面で、入力の後に選んでも、入力は保たれる。申し込みには、選び直した言語が添えられる', async () => {
    const context = render(language)
    await signedIn(context)
    fireEvent.click(screen.getByRole('button', { name: t('header.account') }))
    await happen(() => context.account.contactCalls[0]?.resolve({ kind: 'loaded', contact: 'alice@example.com' }))
    const section = (title: string): HTMLElement => screen.getByRole('heading', { name: title }).closest('section') as HTMLElement
    const fillIn = (title: string, label: string, value: string): void => {
      fireEvent.change(within(section(title)).getByLabelText(label), { target: { value } })
    }
    fillIn(t('contactChangeRequest.title'), t('field.currentSecret.label'), 'current passphrase')
    fillIn(t('contactChangeRequest.title'), t('field.newContact.label'), 'new@example.com')

    selectLanguage(other)

    const changeSection = section(o('contactChangeRequest.title'))
    expect(within(changeSection).getByLabelText<HTMLInputElement>(o('field.newContact.label')).value).toBe('new@example.com')
    fireEvent.click(within(changeSection).getByRole('button', { name: o('contactChangeRequest.submit') }))
    expect(context.account.changeCalls[0]?.request).toMatchObject({ currentSecret: 'current passphrase', contact: 'new@example.com', displayLanguage: other })
    await happen(() => context.account.changeCalls[0]?.resolve({ kind: 'rejected', code: 'current_secret_mismatch', fields: [] }))
    expect(within(changeSection).getByRole('alert').textContent).toBe(o('account.error.currentSecretMismatch'))
    // 拒否では、入力を保つ。
    expect(within(changeSection).getByLabelText<HTMLInputElement>(o('field.newContact.label')).value).toBe('new@example.com')
    expect(screen.getByTestId('own-contact').textContent).toBe('alice@example.com')
  })

  it('ML-12: 正しくない入力への表示は、表示言語で示される。フォームは、ブラウザによる検証を行わない', async () => {
    // ログイン。正しくない形の連絡先でも、ブラウザは、送信を妨げない。
    const login = render(language)
    await atLogin(login)
    expect((screen.getByRole('button', { name: t('login.submit') }).closest('form') as HTMLFormElement).noValidate).toBe(true)
    fill(t('field.contact.label'), 'not-a-contact')
    fill(t('field.secret.label'), 'x')
    fireEvent.click(screen.getByRole('button', { name: t('login.submit') }))
    expect(login.auth.loginCalls[0]?.request).toEqual({ contact: 'not-a-contact', secret: 'x' })
    await happen(() => login.auth.loginCalls[0]?.resolve({ kind: 'rejected', code: 'login_failed', fields: [] }))
    expect(screen.getByRole('alert').textContent).toBe(t('login.error.loginFailed'))

    // 登録の申し込み。
    fireEvent.click(screen.getByRole('button', { name: t('login.toSignupRequest') }))
    expect((screen.getByRole('button', { name: t('signupRequest.submit') }).closest('form') as HTMLFormElement).noValidate).toBe(true)
    fill(t('field.contact.label'), 'not-a-contact')
    fireEvent.click(screen.getByRole('button', { name: t('signupRequest.submit') }))
    await happen(() => login.auth.signupCalls[0]?.resolve({ kind: 'rejected', code: 'invalid_fields', fields: ['contact'] }))
    expect(screen.getByRole('alert').textContent).toBe(t('signup.error.invalidFields'))
    expect(input(t('field.contact.label')).getAttribute('aria-invalid')).toBe('true')
    cleanup()

    // 登録を続ける画面。正しくない項目を、表示言語の、項目の名前で挙げる。
    const complete = render(language, 'signup-credential')
    expect((screen.getByRole('button', { name: t('signupComplete.submit') }).closest('form') as HTMLFormElement).noValidate).toBe(true)
    fill(t('field.handle.label'), 'x')
    fill(t('field.displayName.label'), 'y')
    fill(t('field.secret.label'), 'short')
    fireEvent.click(screen.getByRole('button', { name: t('signupComplete.submit') }))
    await happen(() =>
      complete.auth.completeCalls[0]?.resolve({ kind: 'rejected', code: 'invalid_fields', fields: ['handle', 'secret'] }),
    )
    const list = screen.getByRole('list', { name: t('signupComplete.invalidFieldsLabel') })
    expect(within(list).getAllByRole('listitem').map((li) => li.textContent)).toEqual([t('field.handle.label'), t('field.secret.label')])

    selectLanguage(other)
    const translated = screen.getByRole('list', { name: o('signupComplete.invalidFieldsLabel') })
    expect(within(translated).getAllByRole('listitem').map((li) => li.textContent)).toEqual([o('field.handle.label'), o('field.secret.label')])
    expect(screen.getByRole('alert').textContent).toContain(o('signup.error.invalidFields'))
  })

  it('ML-11: ログインの失敗、案内が無効である拒否、相手が見つからない拒否は、理由を区別しない、1つの表示である', async () => {
    // ログインの失敗(連絡先が登録されていない場合も、秘密が違う場合も、同じ拒否である)。
    const login = render(language)
    await atLogin(login)
    fill(t('field.contact.label'), 'nobody@example.com')
    fill(t('field.secret.label'), 'wrong passphrase')
    fireEvent.click(screen.getByRole('button', { name: t('login.submit') }))
    await happen(() => login.auth.loginCalls[0]?.resolve({ kind: 'rejected', code: 'login_failed', fields: [] }))
    expect(screen.getAllByRole('alert').map((e) => e.textContent)).toEqual([t('login.error.loginFailed')])
    cleanup()

    // 案内が無効である拒否(有効期限、使用済み、正しくない資格を、区別しない)。
    const complete = render(language, 'signup-credential')
    fill(t('field.handle.label'), 'Dave_01')
    fill(t('field.displayName.label'), 'Dave')
    fill(t('field.secret.label'), 'dave passphrase for tests')
    fireEvent.click(screen.getByRole('button', { name: t('signupComplete.submit') }))
    await happen(() => complete.auth.completeCalls[0]?.resolve({ kind: 'rejected', code: 'invalid_signup_credential', fields: [] }))
    expect(screen.getAllByRole('alert').map((e) => e.textContent)).toEqual([t('signup.error.invalidSignupCredential')])
    cleanup()

    // 相手が見つからない拒否(存在しない場合と、示せない場合を、区別しない)。
    const chat = render(language)
    await signedIn(chat)
    await happen(() => chat.app.findPeer('nobody'))
    await happen(() => chat.api.peerCalls[0]?.resolve({ kind: 'rejected', code: 'not_found' }))
    expect(screen.getAllByRole('alert').map((e) => e.textContent)).toEqual([t('peerFinder.error.notFound')])
    expect(screen.queryByTestId('found-peer')).toBeNull()
  })

  it('ML-13: 画面の言語の印は、端末の表示言語と一致し、選ぶと変わる', async () => {
    document.documentElement.lang = 'xx'
    const context = render(language)

    expect(document.documentElement.lang).toBe(language)
    await atLogin(context)
    expect(document.documentElement.lang).toBe(language)

    selectLanguage(other)
    expect(document.documentElement.lang).toBe(other)
    selectLanguage(other)
    expect(document.documentElement.lang).toBe(other)
    selectLanguage(language)
    expect(document.documentElement.lang).toBe(language)
  })

  // ML-10: 利用者が入力した内容は、文言の中に差し込まれた場合も、入力された通りに示す。
  it.each([
    ['差し込みの印と同じ形の記述', '{name} {handle} {0}'],
    ['置き換えの記述', "$& $1 $$ $' $`"],
    ['要素の形の記述', '<b>bold</b><img src=x onerror="alert(1)">'],
    ['文言と同じ形の記述', '{name} との会話 Conversation with {name}'],
  ])('ML-10: %s を含む表示名を、会話の名前と、画面に、入力された通りに示す', async (_name, displayName) => {
    const peer: Profile = { handle: 'mallory', displayName, revision: 1 }
    const context = render(language)
    await openConversation(context, [message(1, peer, 'hello')], peer)

    const expectShown = (lang: DisplayLanguage): void => {
      const label = textsOf(lang)('conversation.label').replace('{name}', () => displayName)
      expect(screen.getByRole('region').getAttribute('aria-label')).toBe(label)
      expect(screen.getByTestId('conversation-peer').textContent).toBe(`${displayName}@mallory`)
      expect(screen.getByTestId('found-peer').querySelector('.found-name')?.textContent).toBe(displayName)
      expect(screen.getByTestId('message').querySelector('.message-sender')?.textContent).toBe(displayName)
      // 要素を作らない。
      expect(document.querySelector('b, img, script')).toBeNull()
    }
    expectShown(language)
    selectLanguage(other)
    expectShown(other)
  })

  it('RC-18: 切断の表示は、表示言語で示され、示したまま選び直すと、選んだ表示言語になる', async () => {
    const context = render(language)
    await signedIn(context)
    await happen(() => context.realtime.latest.listener.onClosed(false))
    const banner = screen.getByText(t('app.disconnected'))
    expect(banner.getAttribute('role')).toBe('status')

    selectLanguage(other)

    // 部品は、作り直されない(ML-04)。
    expect(screen.getByText(o('app.disconnected'))).toBe(banner)
  })

  it('ML-10: ログイン中の利用者の、表示名と識別名を、入力された通りに示す。見出しの語は、利用者の表示と分けて示す', async () => {
    const user: Profile = { handle: 'Alice_01', displayName: '{name} <b>$&</b>', revision: 1 }
    const context = render(language)
    await signedIn(context, user)

    expect(screen.getByTestId('current-user').textContent).toBe('{name} <b>$&</b>')
    expect(screen.getByTestId('current-handle').textContent).toBe('@Alice_01')
    expect(screen.getByText(t('header.signedInAs')).tagName).toBe('SPAN')
    expect(document.querySelector('b')).toBeNull()
  })
})

describe('表示言語と、ブラウザ(ML-03、ML-05、ML-14)', () => {
  it('ML-03: 選んだ表示言語は、描画し直した後(再読み込み)も、言語の設定より優先される', async () => {
    const store = new FakeDisplayLanguageStore()
    renderApp(null, { preferred: ['ja'], store })
    expect(screen.getByRole('status').textContent).toBe('ログイン状態を確かめています…')
    selectLanguage('en')
    expect(store.saved).toEqual(['en'])
    cleanup()

    renderApp(null, { preferred: ['ja'], store })

    expect(screen.getByRole('status').textContent).toBe('Checking whether you are logged in…')
    expect(document.documentElement.lang).toBe('en')
  })

  it('ML-14: 日時の表記は、言語の設定が示す地域によって、変わらない(en-GB と en-US で、同じである)', async () => {
    const received = message(1, bob, 'hello')
    const shown: string[] = []
    for (const preferred of [['en-GB'], ['en-US'], ['en']]) {
      const context = renderApp(null, { preferred })
      await openConversation(context, [received])
      shown.push(screen.getByTestId('message').querySelector('time')?.textContent ?? '')
      cleanup()
    }

    // 送信の日時は、2026-11-21T03:04:01Z である。テストの時刻の基準(Asia/Tokyo)では、同じ日の 12:04 になる。
    expect(shown).toEqual(['Nov 21, 2026, 12:04 PM', 'Nov 21, 2026, 12:04 PM', 'Nov 21, 2026, 12:04 PM'])
  })

  it('ML-14: 日本語の表示言語では、同じ日時を、日本語の表記で示す。日時として読めない値は、そのまま示す', async () => {
    const context = renderApp(null, { preferred: ['ja-JP'] })
    await openConversation(context, [message(1, bob, 'hello'), { ...message(2, bob, 'broken'), sentAt: 'not-a-date' }])

    const times = screen.getAllByTestId('message').map((e) => e.querySelector('time')?.textContent)
    expect(times).toEqual(['2026/11/21 12:04', 'not-a-date'])
  })
})
