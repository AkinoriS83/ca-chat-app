import { describe, expect, it } from 'vitest'

import { ChatApp, SEND_TIMEOUT_MS } from './chatApp'
import type { Conversation, Profile } from './model'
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
  carol,
  conversationWith,
  delivery,
  entry,
  foundPeer,
  listing,
  message,
  sessionOf,
  settled,
  targetOf,
} from './testPorts'

// 「プロフィールの編集」の振る舞い(C-40〜C-43 と、改めた C-4、C-6、C-18、C-25、C-34)。
// テストの名前の PF-01 などは、受け入れ基準の番号、C-40 などは、振る舞いの規則の番号(chatApp.ts の先頭)である。

/** 番号を変えたプロフィール。 */
function revised(profile: Profile, revision: number, changes: Partial<Profile> = {}): Profile {
  return { ...profile, ...changes, revision }
}

function setup() {
  const auth = new FakeAuthApi()
  const account = new FakeAccountApi()
  const api = new FakeChatApi()
  const realtime = new FakeRealtimeChannel()
  const timer = new FakeTimer()
  const app = new ChatApp({
    auth,
    account,
    api,
    realtime,
    timer,
    sendIds: new FakeSendIdSource(),
    entry: new FakeEntryLink(),
    languagePreferences: new FakeLanguagePreferences(),
    languageStore: new FakeDisplayLanguageStore(),
  })
  const conversation = (): Conversation => {
    const c = app.getState().conversation
    if (!c) {
      throw new Error('会話を、開いていない')
    }
    return c
  }
  const user = (): Profile => {
    const session = app.getState().session
    if (session.kind !== 'signedIn') {
      throw new Error('ログインしていない')
    }
    return session.user
  }
  const peerOf = (peer: Profile): Profile | undefined => app.getState().peerProfiles.get(conversationWith(peer))
  const latest = () => realtime.latest.listener

  /** alice としてログインし、受信を開始し、一覧の先頭を、与えた項目で取得し終える。 */
  async function online(entries = listing([])): Promise<void> {
    app.start()
    auth.sessionCalls.at(-1)?.resolve({ kind: 'signedOut' })
    await settled()
    app.login('alice@example.com', 'secret')
    auth.loginCalls.at(-1)?.resolve({ kind: 'completed', session: sessionOf(alice) })
    await settled()
    realtime.latest.ready([])
    api.conversationCalls.at(-1)?.resolve({ kind: 'loaded', entries, nextCursor: null })
    await settled()
  }

  /** 相手を特定して、会話を開き、履歴を、空で取得し終える。established が偽であれば、成立していない会話として開く。 */
  async function opened(peer: Profile, established = true): Promise<void> {
    app.findPeer(peer.handle)
    api.peerCalls.at(-1)?.resolve(foundPeer(peer, established))
    await settled()
    app.openFoundPeer()
    api.historyCalls.at(-1)?.resolve({ kind: 'loaded', messages: [], hasOlder: false, conversation: null })
    await settled()
  }

  async function accountOpened(): Promise<void> {
    app.openAccount()
    account.contactCalls.at(-1)?.resolve({ kind: 'loaded', contact: 'alice@example.com' })
    await settled()
  }

  return { app, auth, account, api, realtime, timer, conversation, user, peerOf, latest, online, opened, accountOpened }
}

describe('プロフィールの保存(C-43)', () => {
  it('PF-01、C-43: 書き換えた項目だけを送り、結果を待つ間は、重ねて行わない。完了で、応答のプロフィールを示す', async () => {
    const t = setup()
    await t.online()
    await t.accountOpened()

    t.app.saveProfile({ displayName: 'Alice Liddell' })
    t.app.saveProfile({ handle: 'alice2' })

    expect(t.account.profileCalls).toHaveLength(1)
    expect(t.account.profileCalls[0]?.request).toEqual({ sessionId: 'session-alice', changes: { displayName: 'Alice Liddell' } })
    expect(t.app.getState().account.profileSave).toEqual({ pending: true, error: null, done: false })

    t.account.profileCalls[0]?.resolve({ kind: 'saved', profile: revised(alice, 2, { displayName: 'Alice Liddell' }) })
    await settled()

    expect(t.app.getState().account.profileSave).toEqual({ pending: false, error: null, done: true })
    expect(t.user()).toEqual(revised(alice, 2, { displayName: 'Alice Liddell' }))
  })

  it('PF-02、C-43: 拒否では、理由と、正しくない項目を示し、本人のプロフィールは、変えない', async () => {
    const t = setup()
    await t.online()
    await t.accountOpened()

    t.app.saveProfile({ handle: 'a', displayName: '' })
    t.account.profileCalls[0]?.resolve({ kind: 'rejected', code: 'invalid_fields', fields: ['handle', 'displayName'] })
    await settled()

    expect(t.app.getState().account.profileSave).toEqual({
      pending: false,
      error: { code: 'invalid_fields', fields: ['handle', 'displayName'] },
      done: false,
    })
    expect(t.user()).toEqual(alice)
  })

  it('PF-05: 完了できなかった場合は、できなかったことを示し、本人のプロフィールは、変えない', async () => {
    const t = setup()
    await t.online()
    await t.accountOpened()

    t.app.saveProfile({ handle: 'alice2' })
    t.account.profileCalls[0]?.resolve({ kind: 'failed' })
    await settled()

    expect(t.app.getState().account.profileSave).toEqual({ pending: false, error: { code: 'failed', fields: [] }, done: false })
    expect(t.user()).toEqual(alice)
  })

  it('C-36: アカウントの画面を開き直すと、結果を待っていない保存の状態は、最初の値に戻る', async () => {
    const t = setup()
    await t.online()
    await t.accountOpened()
    t.app.saveProfile({ handle: 'alice2' })
    t.account.profileCalls[0]?.resolve({ kind: 'rejected', code: 'handle_taken', fields: [] })
    await settled()

    t.app.closeAccount()
    await t.accountOpened()

    expect(t.app.getState().account.profileSave).toEqual({ pending: false, error: null, done: false })
  })

  it('C-14: 保存が、認証の拒否を受けると、ログイン状態を終える', async () => {
    const t = setup()
    await t.online()
    await t.accountOpened()

    t.app.saveProfile({ handle: 'alice2' })
    t.account.profileCalls[0]?.resolve({ kind: 'rejected', code: 'unauthenticated', fields: [] })
    await settled()

    expect(t.app.getState().session.kind).toBe('signedOut')
  })
})

describe('本人のプロフィール(C-42)', () => {
  it('PF-11: 受信の開始の知らせ、変更の配信、保存の応答の、どの順で届いても、番号が大きいものを示す', async () => {
    const t = setup()
    await t.online()
    await t.accountOpened()
    t.app.saveProfile({ displayName: 'Second' })

    // 2回目の変更(番号 3)が、配信で先に届き、1回目の保存(番号 2)の応答が、後に届く。
    t.latest().onProfile({ conversationId: null, profile: revised(alice, 3, { displayName: 'Third' }) })
    t.account.profileCalls[0]?.resolve({ kind: 'saved', profile: revised(alice, 2, { displayName: 'Second' }) })
    await settled()

    expect(t.user()).toEqual(revised(alice, 3, { displayName: 'Third' }))
    // 保存は、完了したと示す。
    expect(t.app.getState().account.profileSave.done).toBe(true)

    // 再接続の、受信の開始の知らせ(古い番号)は、採らない。新しい番号は、採る。
    t.latest().onClosed(false)
    t.realtime.latest.ready([], revised(alice, 1))
    expect(t.user().revision).toBe(3)
    // 復帰の回を終えてから、もう一度、切断する。
    t.api.conversationCalls.at(-1)?.resolve({ kind: 'loaded', entries: listing([]), nextCursor: null })
    await settled()
    t.latest().onClosed(false)
    t.realtime.latest.ready([], revised(alice, 4, { handle: 'alice4' }))
    expect(t.user()).toEqual(revised(alice, 4, { handle: 'alice4' }))
  })

  it('PF-10、C-42: ログイン状態を確かめる応答が運ぶ、新しいプロフィールを採る', async () => {
    const t = setup()
    await t.online()

    // 切断し、切断中の試みが、受信を開始する前に失敗すると、確かめる操作を行う(C-29)。
    t.latest().onClosed(false)
    t.latest().onClosed(false)
    await settled()
    t.auth.sessionCalls.at(-1)?.resolve({ kind: 'signedIn', session: sessionOf(revised(alice, 5, { displayName: 'Renamed' })) })
    await settled()

    expect(t.user()).toEqual(revised(alice, 5, { displayName: 'Renamed' }))
  })

  it('PF-15: 本人の識別名が変わった後も、自分のメッセージは、own で見分け、送信を完了する', async () => {
    const t = setup()
    await t.online()
    await t.opened(bob)
    t.app.setDraft('hello')
    t.app.send()

    t.latest().onProfile({ conversationId: null, profile: revised(alice, 2, { handle: 'alice2' }) })
    // bob のメッセージは、送信の識別子が一致しても、送信を完了しない。
    t.latest().onMessage(delivery([alice, bob], message(1, bob, 'from bob', 'send-1')))
    expect(t.conversation().outgoing.map((o) => o.status)).toEqual(['sending'])

    t.latest().onMessage(delivery([alice, bob], message(2, alice, 'hello', 'send-1')))
    expect(t.conversation().outgoing).toEqual([])
    expect(t.conversation().messages.map((m) => [m.seq, m.own])).toEqual([
      [1, false],
      [2, true],
    ])
  })
})

describe('相手のプロフィール(C-42)', () => {
  it('PF-11: 一覧、配信、履歴、変更の配信の、どの順で届いても、番号が大きいものを、会話ごとに保持する', async () => {
    const t = setup()
    await t.online(listing([entry(bob, 1, 1_000_000)]))
    expect(t.peerOf(bob)).toEqual(bob)

    // 変更の配信(番号 3)の後に、古い番号のメッセージの配信が届く。
    t.latest().onProfile({ conversationId: conversationWith(bob), profile: revised(bob, 3, { displayName: 'Bob 3' }) })
    t.latest().onMessage({ message: message(2, bob), peer: revised(bob, 2, { displayName: 'Bob 2' }) })
    expect(t.peerOf(bob)).toEqual(revised(bob, 3, { displayName: 'Bob 3' }))

    // 履歴の応答(古い番号)は、採らない。新しい番号の配信は、採る。
    await t.opened(bob)
    t.api.historyCalls.at(-1)?.resolve({
      kind: 'loaded',
      messages: [],
      hasOlder: false,
      conversation: { conversationId: conversationWith(bob), peer: revised(bob, 2) },
    })
    await settled()
    expect(t.peerOf(bob)?.revision).toBe(3)
    t.latest().onMessage({ message: message(3, bob), peer: revised(bob, 4, { handle: 'bobby' }) })
    expect(t.peerOf(bob)).toEqual(revised(bob, 4, { handle: 'bobby' }))

    // 一覧の続きの応答(古い番号)も、採らない。
    t.app.loadMoreConversations()
    expect(t.peerOf(bob)?.revision).toBe(4)
  })

  it('C-42: 一覧と会話にない会話の、変更の配信も、保持する', async () => {
    const t = setup()
    await t.online()

    t.latest().onProfile({ conversationId: conversationWith(carol), profile: revised(carol, 2, { displayName: 'Carol 2' }) })

    expect(t.peerOf(carol)).toEqual(revised(carol, 2, { displayName: 'Carol 2' }))
    expect(t.app.getState().conversations.entries).toEqual([])
  })

  it('C-18、C-42: 相手の特定の応答が、成立した会話を運べば、相手のプロフィールを、番号とともに採る', async () => {
    const t = setup()
    await t.online()

    t.app.findPeer('bob')
    t.api.peerCalls.at(-1)?.resolve(foundPeer(revised(bob, 7, { displayName: 'Bob 7' })))
    await settled()

    expect(t.peerOf(bob)).toEqual(revised(bob, 7, { displayName: 'Bob 7' }))
  })

  it('PF-17: 切断している間、示していたプロフィールを保ち、復帰の一覧が運ぶ、新しいプロフィールを採る', async () => {
    const t = setup()
    await t.online(listing([entry(bob, 1, 1_000_000)]))
    const before = t.app.getState().peerProfiles

    t.latest().onClosed(false)
    expect(t.app.getState().disconnected).toBe(true)
    expect(t.app.getState().peerProfiles).toBe(before)
    // 前の接続から届いた変更は、捨てる(C-28)。
    t.realtime.connections[0]?.listener.onProfile({ conversationId: conversationWith(bob), profile: revised(bob, 9) })
    expect(t.peerOf(bob)).toEqual(bob)

    // 復帰の回の一覧(C-32)が、切断中の変更を運ぶ。
    t.realtime.latest.ready([], revised(alice, 2, { displayName: 'Alice 2' }))
    t.api.conversationCalls.at(-1)?.resolve({
      kind: 'loaded',
      entries: [{ entry: entry(bob, 1, 1_000_000), peer: revised(bob, 2, { handle: 'bobby', displayName: 'Bobby' }) }],
      nextCursor: null,
    })
    await settled()

    expect(t.app.getState().disconnected).toBe(false)
    expect(t.peerOf(bob)).toEqual(revised(bob, 2, { handle: 'bobby', displayName: 'Bobby' }))
    expect(t.user()).toEqual(revised(alice, 2, { displayName: 'Alice 2' }))
  })

  it('C-1: ログイン状態の終わりで、相手のプロフィールを捨てる', async () => {
    const t = setup()
    await t.online(listing([entry(bob, 1, 1_000_000)]))

    t.latest().onClosed(true)

    expect(t.app.getState().peerProfiles.size).toBe(0)
  })
})

describe('会話の指定(C-40)', () => {
  it('PF-13: 成立した会話への操作(履歴、遡る取得、送信)は、会話の識別子で指定する', async () => {
    const t = setup()
    await t.online()
    t.app.findPeer('bob')
    t.api.peerCalls.at(-1)?.resolve(foundPeer(bob))
    await settled()
    t.app.openFoundPeer()
    t.api.historyCalls.at(-1)?.resolve({ kind: 'loaded', messages: [message(5, bob)], hasOlder: true, conversation: null })
    await settled()

    t.app.loadOlderMessages()
    t.app.setDraft('hi')
    t.app.send()

    expect(t.api.historyCalls.map((c) => c.request.target)).toEqual([targetOf(bob), targetOf(bob)])
    expect(t.api.sendCalls[0]?.request.target).toEqual(targetOf(bob))
  })

  it('PF-13: 一覧から開いた会話は、相手を特定せずに、会話の識別子で指定する', async () => {
    const t = setup()
    await t.online(listing([entry(bob, 1, 1_000_000)]))

    t.app.openConversation(conversationWith(bob))

    expect(t.api.peerCalls).toHaveLength(0)
    expect(t.api.historyCalls[0]?.request.target).toEqual(targetOf(bob))
    expect(t.conversation().ref).toEqual({ kind: 'established', conversationId: conversationWith(bob) })
  })

  it('PF-08: 成立していない会話への操作(履歴、送信)は、識別名で指定する', async () => {
    const t = setup()
    await t.online()

    await t.opened(carol, false)
    t.app.setDraft('hi')
    t.app.send()

    expect(t.conversation().ref).toEqual({ kind: 'pending', peer: { handle: 'carol', displayName: 'Carol' } })
    expect(t.api.historyCalls[0]?.request.target).toEqual({ kind: 'peer', handle: 'carol' })
    expect(t.api.sendCalls[0]?.request.target).toEqual({ kind: 'peer', handle: 'carol' })
  })
})

describe('会話の成立を知る(C-41)', () => {
  const carolConversation = conversationWith(carol)
  const established = { kind: 'established', conversationId: carolConversation }

  it('C-41(1): 送信の完了の応答で成立を知り、参照を改め、保っている内容と、送信中の試行を移す。相手は、番号 0 で採る', async () => {
    const t = setup()
    await t.online()
    await t.opened(carol, false)
    t.app.setDraft('first')
    t.app.send()
    t.app.setDraft('second')
    t.app.send()
    t.app.setDraft('typing')

    t.api.sendCalls[0]?.resolve({ kind: 'completed', message: message(1, alice, 'first', 'send-1', carolConversation) })
    await settled()

    expect(t.conversation().ref).toEqual(established)
    expect(t.conversation().messages.map((m) => m.body)).toEqual(['first'])
    expect(t.conversation().outgoing.map((o) => [o.sendId, o.status])).toEqual([['send-2', 'sending']])
    expect(t.conversation().draft).toBe('typing')
    // DD-25: 送信の完了の応答は、プロフィールを運ばない。特定の結果の識別名と表示名を、番号 0 で採る。
    expect(t.peerOf(carol)).toEqual(revised(carol, 0))
    expect(t.app.getState().conversations.entries.map((e) => e.conversationId)).toEqual([carolConversation])

    // 移した試行の、完了の応答と、後の送信は、会話の識別子で行い、成立した会話に反映する。
    t.api.sendCalls[1]?.resolve({ kind: 'completed', message: message(2, alice, 'second', 'send-2', carolConversation) })
    await settled()
    expect(t.conversation().outgoing).toEqual([])
    expect(t.conversation().messages.map((m) => m.body)).toEqual(['first', 'second'])
    t.app.send()
    expect(t.api.sendCalls[2]?.request.target).toEqual(targetOf(carol))
  })

  it('C-41(1)、C-42: 成立を知った後に届く、番号のあるプロフィールは、番号 0 のものに代えて採る', async () => {
    const t = setup()
    await t.online()
    await t.opened(carol, false)
    t.app.setDraft('first')
    t.app.send()
    t.api.sendCalls[0]?.resolve({ kind: 'completed', message: message(1, alice, 'first', 'send-1', carolConversation) })
    await settled()

    t.latest().onMessage({ message: message(2, carol), peer: revised(carol, 1) })

    expect(t.peerOf(carol)).toEqual(revised(carol, 1))
  })

  it('C-41(2): 自分のメッセージの配信が、送信中の試行と一致すれば、成立を知る。後から届く完了の応答は、加わらない', async () => {
    const t = setup()
    await t.online()
    await t.opened(carol, false)
    t.app.setDraft('first')
    t.app.send()

    t.latest().onMessage(delivery([alice, carol], message(1, alice, 'first', 'send-1')))

    expect(t.conversation().ref).toEqual(established)
    expect(t.conversation().outgoing).toEqual([])
    expect(t.peerOf(carol)).toEqual(carol)

    t.api.sendCalls[0]?.resolve({ kind: 'completed', message: message(1, alice, 'first', 'send-1', carolConversation) })
    await settled()
    expect(t.conversation().messages.map((m) => m.seq)).toEqual([1])
  })

  it('C-41(3): 相手のメッセージの配信が、知らない会話の識別子と、一致する識別名を運べば、成立を知る。移した試行は、時間切れで、成立した会話で失敗になる', async () => {
    const t = setup()
    await t.online()
    await t.opened(carol, false)
    t.app.setDraft('first')
    t.app.send()
    t.app.setDraft('typing')

    t.latest().onMessage(delivery([alice, carol], message(1, carol, 'from carol')))

    expect(t.conversation().ref).toEqual(established)
    expect(t.conversation().messages.map((m) => m.body)).toEqual(['from carol'])
    expect(t.conversation().draft).toBe('typing')
    expect(t.conversation().outgoing.map((o) => o.status)).toEqual(['sending'])

    t.timer.advance(SEND_TIMEOUT_MS)
    expect(t.conversation().outgoing.map((o) => o.status)).toEqual(['failed'])

    // 送り直しは、会話の識別子で行う。
    t.app.resend('send-1')
    expect(t.api.sendCalls.at(-1)?.request.target).toEqual(targetOf(carol))
  })

  it('C-41(3): 一覧の応答が、成立を知らせる', async () => {
    const t = setup()
    await t.online()
    await t.opened(carol, false)
    t.app.setDraft('typing')

    // 切断からの復帰の一覧が、carol との会話を運ぶ。
    t.latest().onClosed(false)
    t.realtime.latest.ready([])
    t.api.conversationCalls.at(-1)?.resolve({ kind: 'loaded', entries: listing([entry(carol, 1, 1_000_000)]), nextCursor: null })
    await settled()

    expect(t.conversation().ref).toEqual(established)
    expect(t.conversation().draft).toBe('typing')
  })

  it('C-41(3): 開いていない会話の成立を知ると、保っている内容だけを移す', async () => {
    const t = setup()
    await t.online()
    await t.opened(carol, false)
    t.app.setDraft('kept for carol')
    await t.opened(bob)

    t.latest().onMessage(delivery([alice, carol], message(1, carol, 'from carol')))

    expect(t.conversation().ref).toEqual({ kind: 'established', conversationId: conversationWith(bob) })
    expect(t.conversation().messages).toEqual([])
    t.app.openConversation(carolConversation)
    expect(t.conversation().ref).toEqual(established)
    expect(t.conversation().draft).toBe('kept for carol')
  })

  it('PF-14: 既に知っている会話の識別子は、識別名が一致しても、成立していない会話に対応付けない', async () => {
    const t = setup()
    // bob との会話(会話の識別子を知っている)。bob は、識別名を変え、dave が、以前の識別名 bob を使い始めた。
    await t.online(listing([entry(bob, 1, 1_000_000)]))
    const daveAsBob: Profile = { handle: 'bob', displayName: 'Dave', revision: 1 }
    await t.opened(daveAsBob, false)
    t.app.setDraft('to dave')

    // 変更を受け取る前の、bob の配信(以前の識別名を運ぶ)。
    t.latest().onMessage(delivery([alice, bob], message(2, bob, 'from old bob')))

    expect(t.conversation().ref).toEqual({ kind: 'pending', peer: { handle: 'bob', displayName: 'Dave' } })
    expect(t.conversation().messages).toEqual([])
    expect(t.conversation().draft).toBe('to dave')
  })

  it('C-41(3): 識別名が一致しない会話には、対応付けない(大文字と小文字の違いを含む)', async () => {
    const t = setup()
    await t.online()
    await t.opened(carol, false)

    t.latest().onMessage({ message: message(1, carol), peer: revised(carol, 1, { handle: 'Carol' }) })

    expect(t.conversation().ref.kind).toBe('pending')
    expect(t.conversation().messages).toEqual([])
  })
})
