import { describe, expect, it } from 'vitest'

import { ChatApp } from './chatApp'
import type { EntryCredential, UserProfile } from './model'
import {
  FakeAccountApi,
  FakeAuthApi,
  FakeChatApi,
  FakeDisplayLanguageStore,
  FakeEntryLink,
  FakeLanguagePreferences,
  FakeRealtimeChannel,
  FakeSendIdSource,
  FakeTimer,
  alice,
  bob,
  sessionOf,
  settled,
} from './testPorts'

// 「秘密と連絡先」の振る舞い(C-35〜C-39 と、改めた C-1、C-13、C-15、C-19、C-22)。
// テストの名前の SC-01 などは、受け入れ基準の番号、C-35 などは、振る舞いの規則の番号(chatApp.ts の先頭)である。

function setup(credential: EntryCredential | null = null, preferred: readonly string[] = ['ja']) {
  const auth = new FakeAuthApi()
  const account = new FakeAccountApi()
  const api = new FakeChatApi()
  const realtime = new FakeRealtimeChannel()
  const entry = new FakeEntryLink(credential)
  const app = new ChatApp({
    auth,
    account,
    api,
    realtime,
    timer: new FakeTimer(),
    sendIds: new FakeSendIdSource(),
    entry,
    languagePreferences: new FakeLanguagePreferences(preferred),
    languageStore: new FakeDisplayLanguageStore(),
  })
  const session = () => app.getState().session
  const state = () => app.getState().account

  async function signedOut(): Promise<void> {
    app.start()
    auth.sessionCalls.at(-1)?.resolve({ kind: 'signedOut' })
    await settled()
  }

  async function signIn(user: UserProfile = alice): Promise<void> {
    if (session().kind === 'checking') {
      await signedOut()
    }
    app.login(`${user.handle}@example.com`, 'secret')
    auth.loginCalls.at(-1)?.resolve({ kind: 'completed', session: sessionOf(user) })
    await settled()
  }

  async function accountOpened(): Promise<void> {
    await signIn()
    app.openAccount()
    account.contactCalls.at(-1)?.resolve({ kind: 'loaded', contact: 'alice@example.com' })
    await settled()
  }

  return { app, auth, account, api, realtime, entry, session, state, signedOut, signIn, accountOpened }
}

const resetEntry: EntryCredential = { kind: 'secretReset', credential: 'reset-credential' }
const changeEntry: EntryCredential = { kind: 'contactChange', credential: 'change-credential' }

describe('再設定(C-35、C-13、C-19、C-22)', () => {
  it('SC-01: 申し込みは、その時点の表示言語を添え、完了で、案内を送ったことを示す', async () => {
    const t = setup()
    await t.signedOut()
    t.app.showSecretResetRequest()
    t.app.selectDisplayLanguage('en')
    t.app.requestSecretReset('alice@example.com')

    expect(t.session()).toMatchObject({ screen: 'secretResetRequest', pending: true })
    expect(t.auth.resetCalls[0]?.request).toEqual({ contact: 'alice@example.com', displayLanguage: 'en' })
    t.auth.resetCalls[0]?.resolve({ kind: 'completed' })
    await settled()
    expect(t.session()).toMatchObject({ screen: 'secretResetRequest', pending: false, notice: 'secretResetRequested' })
  })

  it('SC-06: 案内から開くと、ログイン状態に依らず、続ける画面を示す。拒否では、同じ画面に留まり、資格を保つ', async () => {
    const t = setup(resetEntry)
    t.app.start()
    expect(t.auth.sessionCalls).toHaveLength(0)
    expect(t.session()).toMatchObject({ kind: 'signedOut', screen: 'secretResetComplete' })

    t.app.completeSecretReset('short')
    expect(t.auth.resetCompleteCalls[0]?.request).toEqual({ credential: 'reset-credential', secret: 'short' })
    t.auth.resetCompleteCalls[0]?.resolve({ kind: 'rejected', code: 'invalid_fields', fields: ['secret'] })
    await settled()
    expect(t.session()).toMatchObject({ screen: 'secretResetComplete', error: { code: 'invalid_fields', fields: ['secret'] } })

    t.app.completeSecretReset('alice new passphrase')
    expect(t.auth.resetCompleteCalls[1]?.request.credential).toBe('reset-credential')
    t.auth.resetCompleteCalls[1]?.resolve({ kind: 'completed' })
    await settled()
    expect(t.session()).toMatchObject({ screen: 'login', notice: 'secretResetCompleted' })
    // 資格は、捨てている。
    t.app.completeSecretReset('again')
    expect(t.auth.resetCompleteCalls).toHaveLength(2)
  })

  it('C-19: 結果を待つ間は、画面を切り替えない。続ける画面を離れると、再設定の資格を捨てる', async () => {
    const t = setup(resetEntry)
    t.app.start()
    t.app.completeSecretReset('x')
    t.app.showLogin()
    expect(t.session()).toMatchObject({ screen: 'secretResetComplete', pending: true })
    t.auth.resetCompleteCalls[0]?.resolve({ kind: 'failed' })
    await settled()
    t.app.showLogin()
    expect(t.session()).toMatchObject({ screen: 'login' })
    t.app.completeSecretReset('y')
    expect(t.auth.resetCompleteCalls).toHaveLength(1)
  })
})

describe('アカウントの画面(C-36)', () => {
  it('SC-23: 開くたびに、連絡先を取得し、閉じると、捨てる。開いている会話は、変えない', async () => {
    const t = setup()
    await t.signIn()
    t.realtime.latest.listener.onReady([])
    t.app.findPeer('bob')
    t.api.peerCalls[0]?.resolve({ kind: 'found', peer: bob })
    await settled()
    t.app.openFoundPeer()
    const conversation = t.app.getState().conversation

    t.app.openAccount()
    expect(t.state()).toMatchObject({ view: 'settings', contact: { status: 'loading', value: null } })
    expect(t.account.contactCalls[0]?.request.sessionId).toBe(sessionOf(alice).sessionId)
    t.account.contactCalls[0]?.resolve({ kind: 'loaded', contact: 'alice@example.com' })
    await settled()
    expect(t.state().contact).toEqual({ status: 'loaded', value: 'alice@example.com' })
    expect(t.app.getState().conversation).toBe(conversation)

    t.app.closeAccount()
    expect(t.state()).toMatchObject({ view: 'closed', contact: { status: 'loading', value: null } })
    t.app.openAccount()
    expect(t.account.contactCalls).toHaveLength(2)
  })

  it('DD-21: 取得できなかった場合は、そのことを示し、取得し直せる。会話を開く操作は、表示を閉じる', async () => {
    const t = setup()
    await t.signIn()
    t.app.openAccount()
    t.account.contactCalls[0]?.resolve({ kind: 'failed' })
    await settled()
    expect(t.state().contact.status).toBe('failed')
    t.app.retryOwnContact()
    expect(t.account.contactCalls).toHaveLength(2)

    t.app.findPeer('bob')
    t.api.peerCalls[0]?.resolve({ kind: 'found', peer: bob })
    await settled()
    t.app.openFoundPeer()
    expect(t.state().view).toBe('closed')
    // 閉じた後に届いた取得の結果は、捨てる。
    t.account.contactCalls[1]?.resolve({ kind: 'loaded', contact: 'alice@example.com' })
    await settled()
    expect(t.state().contact.status).toBe('loading')
  })

  it('C-14: 取得が、認証の拒否を受けると、ログインし直しを求める', async () => {
    const t = setup()
    await t.signIn()
    t.app.openAccount()
    t.account.contactCalls[0]?.resolve({ kind: 'rejected', code: 'unauthenticated', fields: [] })
    await settled()
    expect(t.session()).toMatchObject({ kind: 'signedOut', notice: 'sessionEnded' })
    expect(t.state().view).toBe('closed')
  })
})

describe('秘密の変更(C-37)と、連絡先の変更の申し込み(C-38)', () => {
  it('SC-10、SC-12: 結果を待つ間は、重ねて行わない。拒否では、理由を示す。完了で、完了したことを示す。ログイン状態は、変えない', async () => {
    const t = setup()
    await t.accountOpened()
    const connections = t.realtime.connections.length

    t.app.changeSecret('wrong', 'new passphrase')
    t.app.changeSecret('wrong', 'new passphrase')
    expect(t.account.secretCalls).toHaveLength(1)
    expect(t.account.secretCalls[0]?.request).toEqual({ sessionId: sessionOf(alice).sessionId, currentSecret: 'wrong', secret: 'new passphrase' })
    t.account.secretCalls[0]?.resolve({ kind: 'rejected', code: 'current_secret_mismatch', fields: [] })
    await settled()
    expect(t.state().secretChange).toEqual({ pending: false, error: { code: 'current_secret_mismatch', fields: [] }, done: false })

    t.app.changeSecret('right', 'new passphrase')
    t.account.secretCalls[1]?.resolve({ kind: 'completed' })
    await settled()
    expect(t.state().secretChange).toEqual({ pending: false, error: null, done: true })
    expect(t.session().kind).toBe('signedIn')
    expect(t.realtime.connections).toHaveLength(connections)
  })

  it('SC-15、C-22: 連絡先の変更の申し込みは、表示言語を添える。完了で、示している連絡先は、変えない', async () => {
    const t = setup(null, ['en'])
    await t.accountOpened()
    t.app.requestContactChange('secret', 'new@example.com')
    expect(t.account.changeCalls[0]?.request).toEqual({
      sessionId: sessionOf(alice).sessionId,
      currentSecret: 'secret',
      contact: 'new@example.com',
      displayLanguage: 'en',
    })
    t.account.changeCalls[0]?.resolve({ kind: 'completed' })
    await settled()
    expect(t.state().contactChangeRequest.done).toBe(true)
    expect(t.state().contact.value).toBe('alice@example.com')
  })

  it('C-36: 結果は、表示を閉じても反映する。開き直すと、結果を待っていない操作の状態を、最初の値に戻す', async () => {
    const t = setup()
    await t.accountOpened()
    t.app.changeSecret('a', 'b')
    t.app.requestContactChange('a', 'x@example.com')
    t.account.changeCalls[0]?.resolve({ kind: 'rejected', code: 'contact_unchanged', fields: [] })
    await settled()
    t.app.closeAccount()
    t.account.secretCalls[0]?.resolve({ kind: 'completed' })
    await settled()
    expect(t.state().secretChange.done).toBe(true)

    t.app.changeSecret('c', 'd')
    t.app.openAccount()
    expect(t.state().secretChange.pending).toBe(true)
    expect(t.state().contactChangeRequest).toEqual({ pending: false, error: null, done: false })
  })

  it('C-1: ログイン状態の終わりで、アカウントの状態を捨て、それより前の結果を捨てる', async () => {
    const t = setup()
    await t.accountOpened()
    t.app.changeSecret('a', 'b')
    t.realtime.latest.listener.onClosed(true)
    await settled()
    expect(t.state()).toMatchObject({ view: 'closed', contact: { value: null }, secretChange: { pending: false } })
    t.account.secretCalls[0]?.resolve({ kind: 'completed' })
    await settled()
    expect(t.state().secretChange.done).toBe(false)
  })
})

describe('連絡先の変更の確認(C-39、C-13、C-15)', () => {
  it('SC-16: ログイン中に案内を開くと、確認を続ける画面を示す。完了で、資格を捨て、変更したことを示して、連絡先を取得し直す', async () => {
    const t = setup(changeEntry)
    t.app.start()
    expect(t.auth.sessionCalls).toHaveLength(1)
    t.auth.sessionCalls[0]?.resolve({ kind: 'signedIn', session: sessionOf(alice) })
    await settled()
    expect(t.state().view).toBe('contactChangeConfirm')
    expect(t.account.contactCalls).toHaveLength(0)

    t.app.completeContactChange()
    expect(t.account.confirmCalls[0]?.request).toEqual({ sessionId: sessionOf(alice).sessionId, credential: 'change-credential' })
    t.account.confirmCalls[0]?.resolve({ kind: 'completed' })
    await settled()
    expect(t.state()).toMatchObject({ view: 'settings', contactChangeConfirm: { done: true } })
    t.account.contactCalls[0]?.resolve({ kind: 'loaded', contact: 'new@example.com' })
    await settled()
    expect(t.state().contact.value).toBe('new@example.com')

    // 資格は、捨てている。開く操作は、アカウントの画面を示す。
    t.app.openAccount()
    expect(t.state().view).toBe('settings')
  })

  it('SC-16、DD-03: ログインしていなければ、ログインが要ることを示す。ログインの後に、確認を続ける画面を示す。拒否の後、資格を保ったまま、別の利用者でログインし直して、完了できる', async () => {
    const t = setup(changeEntry)
    await t.signedOut()
    expect(t.session()).toMatchObject({ screen: 'login', notice: 'contactChangeLoginRequired' })

    await t.signIn(bob)
    expect(t.state().view).toBe('contactChangeConfirm')
    t.app.completeContactChange()
    t.account.confirmCalls[0]?.resolve({ kind: 'rejected', code: 'invalid_contact_change_credential', fields: [] })
    await settled()
    expect(t.state()).toMatchObject({ view: 'contactChangeConfirm', contactChangeConfirm: { error: { code: 'invalid_contact_change_credential' } } })

    t.app.logout()
    t.auth.logoutCalls[0]?.resolve({ kind: 'completed' })
    await settled()
    await t.signIn(alice)
    expect(t.state().view).toBe('contactChangeConfirm')
    t.app.completeContactChange()
    expect(t.account.confirmCalls[1]?.request.credential).toBe('change-credential')
  })

  it('C-39: 「やめる」は、資格を捨て、表示を閉じる', async () => {
    const t = setup(changeEntry)
    t.app.start()
    t.auth.sessionCalls[0]?.resolve({ kind: 'signedIn', session: sessionOf(alice) })
    await settled()
    t.app.cancelContactChange()
    expect(t.state().view).toBe('closed')
    t.app.completeContactChange()
    expect(t.account.confirmCalls).toHaveLength(0)
  })
})
