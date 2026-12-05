import { describe, expect, it } from 'vitest'

import { ChatApp } from './chatApp'
import type { ConversationEntry, Message, Profile, UserProfile } from './model'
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
  refOf,
  sessionOf,
  settled,
  targetOf,
} from './testPorts'

// 「会話の一覧と履歴」の振る舞い(C-23〜C-27 と、改めた C-1、C-2、C-4、C-6、C-11、C-12)。
// テストの名前の C-23 などは、振る舞いの規則の番号である(chatApp.ts の先頭)。

const dave: Profile = { handle: 'dave', displayName: 'Dave', revision: 1 }

function setup() {
  const auth = new FakeAuthApi()
  const api = new FakeChatApi()
  const realtime = new FakeRealtimeChannel()
  const timer = new FakeTimer()
  const app = new ChatApp({
    auth,
    account: new FakeAccountApi(),
    api,
    realtime,
    timer,
    sendIds: new FakeSendIdSource(),
    entry: new FakeEntryLink(),
    languagePreferences: new FakeLanguagePreferences(),
    languageStore: new FakeDisplayLanguageStore(),
  })
  const list = () => app.getState().conversations
  // 項目の会話の、相手の識別名(テストの会話の識別子は、conv-alice-<相手> である)。
  const handles = () => list().entries.map((e) => e.conversationId.replace('conv-alice-', ''))
  const conversation = () => {
    const c = app.getState().conversation
    if (!c) {
      throw new Error('会話を、開いていない')
    }
    return c
  }

  /** ログインする。ログイン中であれば、ログアウトしてから、ログインする。接続は、ready を受けない。 */
  async function signIn(user: Profile = alice): Promise<void> {
    if (app.getState().session.kind === 'checking') {
      app.start()
      auth.sessionCalls.at(-1)?.resolve({ kind: 'signedOut' })
      await settled()
    }
    if (app.getState().session.kind === 'signedIn') {
      app.logout()
      auth.logoutCalls.at(-1)?.resolve({ kind: 'completed' })
      await settled()
    }
    app.login(`${user.handle}@example.com`, 'secret')
    auth.loginCalls.at(-1)?.resolve({ kind: 'completed', session: sessionOf(user) })
    await settled()
  }

  /** ログインし、接続が ready を受け、一覧の先頭の取得が完了した状態にする。 */
  async function signInWithList(entries: ConversationEntry[], nextCursor: string | null = null): Promise<void> {
    await signIn()
    realtime.latest.ready([])
    api.conversationCalls.at(-1)?.resolve({ kind: 'loaded', entries: listing(entries), nextCursor })
    await settled()
  }

  /** 一覧から会話を開き、履歴の取得を、与えた結果で終える。 */
  async function openFromList(peer: UserProfile, messages: Message[], hasOlder: boolean): Promise<void> {
    app.openConversation(conversationWith(peer))
    api.historyCalls.at(-1)?.resolve({ kind: 'loaded', messages, hasOlder, conversation: null })
    await settled()
  }

  return { app, auth, api, realtime, timer, list, handles, conversation, signIn, signInWithList, openFromList }
}

/** seq の範囲のメッセージ(bob から)。 */
function range(from: number, to: number, sender: UserProfile = bob): Message[] {
  const out: Message[] = []
  for (let seq = from; seq <= to; seq++) {
    out.push(message(seq, sender))
  }
  return out
}

describe('一覧の先頭の取得(C-23)', () => {
  it('CH-01: ログインすると、一覧は最初の値になり、ready を受けた後に、先頭の1回分を取得する', async () => {
    const t = setup()
    await t.signIn()

    expect(t.list()).toEqual({ status: 'loading', entries: [], more: 'unknown' })
    expect(t.api.conversationCalls).toHaveLength(0)

    t.realtime.latest.ready([])
    expect(t.api.conversationCalls.map((c) => c.request)).toEqual([{ sessionId: 'session-alice', cursor: null }])

    t.api.conversationCalls[0]?.resolve({ kind: 'loaded', entries: listing([entry(carol, 3, 20), entry(bob, 1, 10)]), nextCursor: null })
    await settled()
    expect(t.list().status).toBe('loaded')
    expect(t.handles()).toEqual(['carol', 'bob'])
    expect(t.list().more).toBe('none')
  })

  it('接続の確立に失敗した場合と、接続が切れた場合は、その時点で取得する', async () => {
    const t = setup()
    await t.signIn()
    const first = t.realtime.latest
    first.listener.onClosed(false)
    expect(t.api.conversationCalls).toHaveLength(1)
    // 切れた接続から、後から ready が届いても、取得し直さない(C-28。今の接続でない通知は、捨てる)。
    first.ready([])
    expect(t.api.conversationCalls).toHaveLength(1)
  })

  it('CH-01: 会話がない場合は、空の一覧が loaded になる', async () => {
    const t = setup()
    await t.signInWithList([])
    expect(t.list()).toEqual({ status: 'loaded', entries: [], more: 'none' })
  })

  it('CH-07: 完了できなかった場合は、failed にし、配信から統合した項目を保つ。やり直せる', async () => {
    const t = setup()
    await t.signIn()
    t.realtime.latest.ready([])
    t.realtime.latest.listener.onMessage(delivery([alice, carol], message(4, carol)))
    t.api.conversationCalls[0]?.resolve({ kind: 'failed' })
    await settled()

    expect(t.list().status).toBe('failed')
    expect(t.handles()).toEqual(['carol'])

    t.app.retryConversationList()
    expect(t.list().status).toBe('loading')
    t.app.retryConversationList()
    expect(t.api.conversationCalls).toHaveLength(2)
    t.api.conversationCalls[1]?.resolve({ kind: 'loaded', entries: listing([entry(bob, 1, 10)]), nextCursor: null })
    await settled()
    expect(t.list().status).toBe('loaded')
    expect(t.handles()).toEqual(['carol', 'bob'])
  })

  it('CH-07: 認証の拒否のほかの拒否も、failed にする。認証の拒否は、ログイン状態の終わりとする(C-14)', async () => {
    const t = setup()
    await t.signIn()
    t.realtime.latest.ready([])
    t.api.conversationCalls[0]?.resolve({ kind: 'rejected', code: 'invalid_input' })
    await settled()
    expect(t.list().status).toBe('failed')

    t.app.retryConversationList()
    t.api.conversationCalls[1]?.resolve({ kind: 'rejected', code: 'unauthenticated' })
    await settled()
    expect(t.app.getState().session).toMatchObject({ kind: 'signedOut', notice: 'sessionEnded' })
    expect(t.list()).toEqual({ status: 'loading', entries: [], more: 'unknown' })
  })

  it('CH-06: 先頭の取得の間に届いた配信が、応答の後にも残る。応答の古い情報は、捨てる', async () => {
    const t = setup()
    await t.signIn()
    t.realtime.latest.ready([])
    t.realtime.latest.listener.onMessage(delivery([alice, bob], message(5, bob)))
    t.api.conversationCalls[0]?.resolve({ kind: 'loaded', entries: listing([entry(carol, 2, 1), entry(bob, 4, 0)]), nextCursor: null })
    await settled()

    const bobEntry = t.list().entries.find((e) => e.conversationId === conversationWith(bob))
    expect(bobEntry?.lastMessageSeq).toBe(5)
    expect(t.list().entries).toHaveLength(2)
  })
})

describe('一覧の続き(C-24)', () => {
  it('CH-05: 続きがあれば、保持した位置を添えて取得し、加える。最後まで取得すると、求められない', async () => {
    const t = setup()
    await t.signInWithList([entry(bob, 1, 30), entry(carol, 1, 20)], 'cursor-1')
    expect(t.list().more).toBe('available')

    t.app.loadMoreConversations()
    expect(t.list().more).toBe('loading')
    t.app.loadMoreConversations()
    expect(t.api.conversationCalls.map((c) => c.request.cursor)).toEqual([null, 'cursor-1'])

    t.api.conversationCalls[1]?.resolve({ kind: 'loaded', entries: listing([entry(dave, 1, 10)]), nextCursor: null })
    await settled()
    expect(t.handles()).toEqual(['bob', 'carol', 'dave'])
    expect(t.list().more).toBe('none')

    t.app.loadMoreConversations()
    expect(t.api.conversationCalls).toHaveLength(2)
  })

  it('CH-07: 完了できなかった場合は、failed にし、項目と位置を保つ。やり直せる', async () => {
    const t = setup()
    await t.signInWithList([entry(bob, 1, 30)], 'cursor-1')
    t.app.loadMoreConversations()
    t.api.conversationCalls[1]?.resolve({ kind: 'failed' })
    await settled()

    expect(t.list()).toMatchObject({ status: 'loaded', more: 'failed' })
    expect(t.handles()).toEqual(['bob'])

    t.app.loadMoreConversations()
    expect(t.api.conversationCalls[2]?.request.cursor).toBe('cursor-1')
  })

  it('CH-06: 続きの前に届いた、取得していない会話の配信は、先頭に1つだけ示され、続きの応答と重複しない', async () => {
    const t = setup()
    await t.signInWithList([entry(bob, 1, 30)], 'cursor-1')
    // まだ取得していない dave との会話に、メッセージが保管された。
    t.realtime.latest.listener.onMessage(delivery([alice, dave], { ...message(9, dave), sentAtMicros: Number.MAX_SAFE_INTEGER - 1 }))
    expect(t.handles()).toEqual(['dave', 'bob'])

    // 位置は、配信では、変わらない。
    t.app.loadMoreConversations()
    expect(t.api.conversationCalls[1]?.request.cursor).toBe('cursor-1')
    // 続きの応答は、dave の会話を、古い連番で含む。
    t.api.conversationCalls[1]?.resolve({ kind: 'loaded', entries: listing([entry(carol, 1, 20), entry(dave, 8, 10)]), nextCursor: null })
    await settled()

    expect(t.handles()).toEqual(['dave', 'bob', 'carol'])
    expect(t.list().entries.find((e) => e.conversationId === conversationWith(dave))?.lastMessageSeq).toBe(9)
  })
})

describe('配信と完了の応答による、一覧の変化(C-4、C-6、C-25)', () => {
  it('CH-03、CH-04: 配信は、開いている会話に依らず、自分でない参加者を相手として、一覧に統合する', async () => {
    const t = setup()
    await t.signInWithList([entry(bob, 1, 0)])
    await t.openFromList(bob, [message(1, bob)], false)

    // 一覧にない carol との会話が成立した。開いている bob との会話には、加わらない。
    t.realtime.latest.listener.onMessage(delivery([alice, carol], message(1, carol)))
    expect(t.handles()).toEqual(['carol', 'bob'])
    expect(t.list().entries[0]?.conversationId).toBe(conversationWith(carol))
    expect(t.conversation().messages.map((m) => m.seq)).toEqual([1])

    // bob との会話に届くと、先頭に移り、会話の中にも加わる。
    t.realtime.latest.listener.onMessage(delivery([alice, bob], message(2, bob)))
    expect(t.handles()).toEqual(['bob', 'carol'])
    expect(t.conversation().messages.map((m) => m.seq)).toEqual([1, 2])
  })

  it('CH-04: 2つの会話の配信が、日時と逆の順で届いても、日時が新しい順に並ぶ', async () => {
    const t = setup()
    await t.signInWithList([])
    t.realtime.latest.listener.onMessage(delivery([alice, bob], message(2, bob)))
    t.realtime.latest.listener.onMessage(delivery([alice, carol], message(1, carol)))
    expect(t.handles()).toEqual(['bob', 'carol'])
  })

  it('CH-04: 完了の応答は、配信が届かない端末でも、一覧に1回だけ反映する。相手の表示は、変えない', async () => {
    const t = setup()
    await t.signIn()
    // 接続が切れている(配信を受け取れない)。
    t.realtime.latest.listener.onClosed(false)
    t.api.conversationCalls[0]?.resolve({ kind: 'loaded', entries: listing([entry(bob, 1, 0)]), nextCursor: null })
    await settled()
    await t.openFromList(bob, [message(1, bob)], false)

    t.app.setDraft('hello')
    t.app.send()
    t.api.sendCalls[0]?.resolve({ kind: 'completed', message: message(2, alice, 'hello') })
    await settled()

    expect(t.list().entries).toEqual([{ ...entry(bob, 2, 0), lastMessageAt: message(2, alice).sentAt, lastMessageAtMicros: message(2, alice).sentAtMicros }])
  })

  it('CH-03: 一覧にない会話への最初の送信は、完了の応答で、開いていた会話の相手として、一覧に現れる', async () => {
    const t = setup()
    await t.signInWithList([])
    // 成立した会話がない相手(C-18。成立していない会話として開く)。
    t.app.findPeer('carol')
    t.api.peerCalls[0]?.resolve(foundPeer(carol, false))
    await settled()
    t.app.openFoundPeer()
    t.api.historyCalls[0]?.resolve({ kind: 'loaded', messages: [], hasOlder: false, conversation: null })
    await settled()
    // 開いただけでは、現れない。
    expect(t.handles()).toEqual([])

    t.app.setDraft('hi')
    t.app.send()
    const first = message(1, alice, 'hi', 'send-1', conversationWith(carol))
    t.api.sendCalls[0]?.resolve({ kind: 'completed', message: first })
    await settled()
    expect(t.list().entries.map((e) => e.conversationId)).toEqual([conversationWith(carol)])
    // 同じ連番の配信が、後から届いても、1回だけである。
    t.realtime.latest.listener.onMessage(delivery([alice, carol], first))
    expect(t.list().entries).toHaveLength(1)
  })

  it('CH-04、C-11: 結果を待つ間に、会話を切り替えても、完了の応答は、送信した時点の相手として、一覧に反映する。会話には、示さない', async () => {
    const t = setup()
    await t.signInWithList([entry(bob, 1, 0), entry(carol, 1, 1)])
    await t.openFromList(bob, [message(1, bob)], false)
    t.app.setDraft('to bob')
    t.app.send()

    await t.openFromList(carol, [message(1, carol)], false)
    t.api.sendCalls[0]?.resolve({ kind: 'completed', message: message(2, alice, 'to bob') })
    await settled()

    expect(t.list().entries[0]).toMatchObject({ conversationId: conversationWith(bob), lastMessageSeq: 2 })
    expect(t.conversation().ref).toEqual(refOf(carol))
    expect(t.conversation().messages.map((m) => m.body)).toEqual(['message 1'])
  })

  it('CH-09: 結果を待つ間に、会話を切り替えた後の、拒否と、完了できなかったことは、切り替えた先に示さない', async () => {
    const t = setup()
    await t.signInWithList([entry(bob, 1, 0), entry(carol, 1, 1)])
    await t.openFromList(bob, [], false)
    t.app.setDraft('one')
    t.app.send()
    t.app.setDraft('two')
    t.app.send()
    await t.openFromList(carol, [], false)

    t.api.sendCalls[0]?.resolve({ kind: 'rejected', code: 'rate_limited' })
    t.api.sendCalls[1]?.resolve({ kind: 'failed' })
    await settled()
    expect(t.conversation()).toMatchObject({ ref: refOf(carol), draft: '', rejection: null, outgoing: [] })
  })

  it('C-14: 結果を待つ間に、会話を切り替えた後でも、認証の拒否は、ログイン状態の終わりとする', async () => {
    const t = setup()
    await t.signInWithList([entry(bob, 1, 0), entry(carol, 1, 1)])
    await t.openFromList(bob, [], false)
    t.app.setDraft('one')
    t.app.send()
    await t.openFromList(carol, [], false)

    t.api.sendCalls[0]?.resolve({ kind: 'rejected', code: 'unauthenticated' })
    await settled()
    expect(t.app.getState().session).toMatchObject({ kind: 'signedOut', notice: 'sessionEnded' })
  })
})

describe('一覧から会話を開く(C-26、C-12)', () => {
  it('CH-02: 一覧の識別名で、履歴を取得する。相手を特定する操作は、呼ばない', async () => {
    const t = setup()
    await t.signInWithList([entry(bob, 3, 0)])
    t.app.openConversation(conversationWith(bob))

    expect(t.conversation().ref).toEqual(refOf(bob))
    expect(t.api.peerCalls).toHaveLength(0)
    expect(t.api.historyCalls.map((c) => c.request)).toEqual([{ sessionId: 'session-alice', target: targetOf(bob), before: null }])

    t.api.historyCalls[0]?.resolve({ kind: 'loaded', messages: [message(3, bob)], hasOlder: true, conversation: null })
    await settled()
    t.app.setDraft('hi')
    t.app.send()
    expect(t.api.sendCalls[0]?.request.target).toEqual(targetOf(bob))
  })

  it('一覧にない識別名では、何もしない', async () => {
    const t = setup()
    await t.signInWithList([entry(bob, 1, 0)])
    t.app.openConversation(conversationWith(carol))
    expect(t.app.getState().conversation).toBeNull()
    expect(t.api.historyCalls).toHaveLength(0)
  })

  it('CH-09、RC-15: 開いている会話を、一覧から選び直すと、状態を保つ。別の会話には、入力中の本文を示さない。戻ると、示す', async () => {
    const t = setup()
    await t.signInWithList([entry(bob, 1, 0), entry(carol, 1, 1)])
    await t.openFromList(bob, [message(1, bob)], false)
    t.app.setDraft('writing')

    t.app.openConversation(conversationWith(bob))
    expect(t.conversation().draft).toBe('writing')
    expect(t.api.historyCalls).toHaveLength(1)

    await t.openFromList(carol, [], false)
    expect(t.conversation()).toMatchObject({ ref: refOf(carol), draft: '' })
    t.app.send()
    expect(t.api.sendCalls).toHaveLength(0)

    await t.openFromList(bob, [message(1, bob)], false)
    expect(t.conversation().draft).toBe('writing')
  })

  it('CH-09: 取得の途中で切り替えた場合、前の会話の履歴と、遡る取得の結果は、切り替えた先に示さない', async () => {
    const t = setup()
    await t.signInWithList([entry(bob, 60, 0), entry(carol, 1, 1)])
    await t.openFromList(bob, range(11, 60), true)
    t.app.loadOlderMessages()
    t.app.openConversation(conversationWith(carol))
    t.app.openConversation(conversationWith(bob))
    t.app.openConversation(conversationWith(carol))

    // 前の会話への結果が、後から届く。
    t.api.historyCalls[1]?.resolve({ kind: 'loaded', messages: range(1, 10), hasOlder: false, conversation: null })
    t.api.historyCalls[2]?.resolve({ kind: 'loaded', messages: [message(1, carol)], hasOlder: false, conversation: null })
    t.api.historyCalls[3]?.resolve({ kind: 'loaded', messages: range(11, 60), hasOlder: true, conversation: null })
    await settled()
    expect(t.conversation().ref).toEqual(refOf(carol))
    expect(t.conversation().messages).toEqual([])
    expect(t.conversation().older).toBe('unknown')
  })
})

describe('遡る取得(C-2、C-27)', () => {
  it('CH-10: 最初の1回分で、より古いメッセージがあれば、遡れる。最も古い連番を添えて取得し、前に加える', async () => {
    const t = setup()
    await t.signInWithList([entry(bob, 51, 0)])
    expect(t.app.getState().conversation).toBeNull()
    t.app.openConversation(conversationWith(bob))
    expect(t.conversation().older).toBe('unknown')
    t.api.historyCalls[0]?.resolve({ kind: 'loaded', messages: range(2, 51), hasOlder: true, conversation: null })
    await settled()
    expect(t.conversation().older).toBe('available')

    t.app.loadOlderMessages()
    expect(t.conversation().older).toBe('loading')
    t.app.loadOlderMessages()
    expect(t.api.historyCalls.map((c) => c.request.before)).toEqual([null, 2])

    t.api.historyCalls[1]?.resolve({ kind: 'loaded', messages: [message(1, bob)], hasOlder: false, conversation: null })
    await settled()
    expect(t.conversation().messages.map((m) => m.seq)).toEqual(range(1, 51).map((m) => m.seq))
    expect(t.conversation().older).toBe('none')
    t.app.loadOlderMessages()
    expect(t.api.historyCalls).toHaveLength(2)
  })

  it('CH-10: 最初の1回分で、より古いメッセージがなければ、none とする。メッセージがない場合も、none とする', async () => {
    const t = setup()
    await t.signInWithList([entry(bob, 50, 0), entry(carol, 1, 1)])
    await t.openFromList(bob, range(1, 50), false)
    expect(t.conversation().older).toBe('none')

    await t.openFromList(carol, [], false)
    expect(t.conversation().older).toBe('none')
  })

  it('CH-11: 遡る取得の前、途中、後に届いた配信は、最新のメッセージとして、1通だけ、連番の順に示す', async () => {
    const t = setup()
    await t.signInWithList([entry(bob, 101, 0)])
    await t.openFromList(bob, range(52, 101), true)

    t.realtime.latest.listener.onMessage(delivery([alice, bob], message(102, bob)))
    t.app.loadOlderMessages()
    expect(t.api.historyCalls[1]?.request.before).toBe(52)
    t.realtime.latest.listener.onMessage(delivery([alice, bob], message(103, bob)))
    t.api.historyCalls[1]?.resolve({ kind: 'loaded', messages: range(2, 51), hasOlder: true, conversation: null })
    await settled()
    t.realtime.latest.listener.onMessage(delivery([alice, bob], message(103, bob)))

    // 最も古い連番は、配信ではなく、履歴の範囲から求める。
    t.app.loadOlderMessages()
    expect(t.api.historyCalls[2]?.request.before).toBe(2)
    t.api.historyCalls[2]?.resolve({ kind: 'loaded', messages: [message(1, bob)], hasOlder: false, conversation: null })
    await settled()

    const seqs = t.conversation().messages.map((m) => m.seq)
    expect(seqs).toEqual(Array.from({ length: 103 }, (_, i) => i + 1))
  })

  it('CH-13: 完了できなかった場合は、failed にし、メッセージを保つ。やり直せる。認証のほかの拒否も、同じである', async () => {
    const t = setup()
    await t.signInWithList([entry(bob, 51, 0)])
    await t.openFromList(bob, range(2, 51), true)

    t.app.loadOlderMessages()
    t.api.historyCalls[1]?.resolve({ kind: 'failed' })
    await settled()
    expect(t.conversation().older).toBe('failed')
    expect(t.conversation().messages).toHaveLength(50)

    t.app.loadOlderMessages()
    t.api.historyCalls[2]?.resolve({ kind: 'rejected', code: 'not_found' })
    await settled()
    expect(t.conversation().older).toBe('failed')
    expect(t.conversation().history).toBe('loaded')

    t.app.loadOlderMessages()
    expect(t.api.historyCalls[3]?.request.before).toBe(2)
    t.api.historyCalls[3]?.resolve({ kind: 'rejected', code: 'unauthenticated' })
    await settled()
    expect(t.app.getState().session).toMatchObject({ kind: 'signedOut', notice: 'sessionEnded' })
  })
})

describe('ログイン状態の終わり(C-1、CH-26)', () => {
  it('ログアウトで、一覧を捨てる。前の利用者の一覧の、後から届いた応答は、反映しない', async () => {
    const t = setup()
    await t.signInWithList([entry(bob, 1, 0)], 'cursor-1')
    t.app.loadMoreConversations()
    const stale = t.api.conversationCalls[1]

    await t.signIn(carol)
    expect(t.list()).toEqual({ status: 'loading', entries: [], more: 'unknown' })

    stale?.resolve({ kind: 'loaded', entries: listing([entry(dave, 1, 0)]), nextCursor: 'cursor-2' })
    await settled()
    expect(t.list()).toEqual({ status: 'loading', entries: [], more: 'unknown' })

    // carol の一覧は、新しい接続の ready の後に、先頭から取得する。
    t.realtime.latest.ready([])
    expect(t.api.conversationCalls.at(-1)?.request).toEqual({ sessionId: 'session-carol', cursor: null })
  })

  it('前の利用者の接続の配信は、一覧に加えない', async () => {
    const t = setup()
    await t.signInWithList([])
    const old = t.realtime.latest
    await t.signIn(carol)
    old.listener.onMessage(delivery([alice, bob], message(1, bob)))
    expect(t.list().entries).toEqual([])
  })
})

describe('復帰の一覧の置き換え(C-32、RC-12)', () => {
  /** 一覧を取得し終えた後に、接続が切れ、新しい接続が受信を開始した状態にする(回が始まる)。 */
  async function recovering(entries: ConversationEntry[], nextCursor: string | null = null) {
    const t = setup()
    await t.signInWithList(entries, nextCursor)
    t.realtime.latest.listener.onClosed(false)
    t.realtime.latest.ready([])
    return t
  }

  it('置き換えまで、それまでの一覧を示す。完了で、先頭の1回分に置き換え、位置と続きを、応答の通りにする', async () => {
    const t = await recovering([entry(bob, 1, 0)])
    const recovery = t.api.conversationCalls.at(-1)
    expect(recovery?.request.cursor).toBeNull()
    expect(t.handles()).toEqual(['bob'])
    expect(t.app.getState().disconnected).toBe(true)

    recovery?.resolve({ kind: 'loaded', entries: listing([entry(carol, 1, 2), entry(bob, 2, 1)]), nextCursor: 'cursor-2' })
    await settled()

    // 切断中に成立した会話と、メッセージが保管された会話が、その時点の並びで現れる。
    expect(t.list()).toEqual({ status: 'loaded', entries: [entry(carol, 1, 2), entry(bob, 2, 1)], more: 'available' })
    expect(t.app.getState().disconnected).toBe(false)
    t.app.loadMoreConversations()
    expect(t.api.conversationCalls.at(-1)?.request.cursor).toBe('cursor-2')
  })

  it('31件以上を持ち、続きを取得していた一覧は、先頭の1回分に置き換わり、続きを求められる', async () => {
    const first = Array.from({ length: 30 }, (_, i) => entry({ handle: `p${String(i).padStart(2, '0')}`, displayName: 'P' }, 1, 100 - i))
    const t = setup()
    await t.signInWithList(first, 'cursor-1')
    t.app.loadMoreConversations()
    t.api.conversationCalls.at(-1)?.resolve({ kind: 'loaded', entries: listing([entry(dave, 1, 0)]), nextCursor: null })
    await settled()
    expect(t.list().entries).toHaveLength(31)

    t.realtime.latest.listener.onClosed(false)
    t.realtime.latest.ready([])
    t.api.conversationCalls.at(-1)?.resolve({ kind: 'loaded', entries: listing(first), nextCursor: 'cursor-3' })
    await settled()

    expect(t.list().entries).toHaveLength(30)
    expect(t.list().more).toBe('available')
  })

  it('開いている会話が、置き換えた一覧に含まれなくても、会話は、開いたままである', async () => {
    const t = setup()
    await t.signInWithList([entry(dave, 1, 0)])
    await t.openFromList(dave, [message(1, dave)], false)
    t.realtime.latest.listener.onClosed(false)
    t.realtime.latest.ready([])

    t.api.conversationCalls.at(-1)?.resolve({ kind: 'loaded', entries: listing([entry(bob, 1, 1)]), nextCursor: 'cursor-2' })
    await settled()

    expect(t.handles()).toEqual(['bob'])
    expect(t.conversation().ref).toEqual(refOf(dave))
  })

  it('C-32: 求めた後に届いた、配信と、送信の完了の応答を、取得した1回分に統合し直す', async () => {
    const t = setup()
    await t.signInWithList([entry(bob, 1, 0)])
    await t.openFromList(bob, [message(1, bob)], false)
    t.realtime.latest.listener.onClosed(false)
    t.realtime.latest.ready([])
    // 求めた後に、carol からの配信と、bob への送信の完了の応答が届く。
    t.realtime.latest.listener.onMessage(delivery([alice, carol], message(5, carol)))
    t.app.setDraft('to bob')
    t.app.send()
    t.api.sendCalls.at(-1)?.resolve({ kind: 'completed', message: message(3, alice, 'to bob') })
    await settled()

    // 応答は、それより前の状態を返す。
    t.api.conversationCalls.at(-1)?.resolve({ kind: 'loaded', entries: listing([entry(bob, 2, 0), entry(dave, 1, -1)]), nextCursor: null })
    await settled()

    // 最後のメッセージの日時が新しい順(carol の5通目、bob の3通目、dave)。
    expect(t.handles()).toEqual(['carol', 'bob', 'dave'])
    expect(t.list().entries.find((e) => e.conversationId === conversationWith(bob))?.lastMessageSeq).toBe(3)
    expect(t.list().entries.find((e) => e.conversationId === conversationWith(carol))?.lastMessageSeq).toBe(5)
  })

  it('RC-D5: 置き換えの前に求めた、続きと先頭の取得の結果は、置き換えた一覧に加えない', async () => {
    const t = setup()
    await t.signInWithList([entry(bob, 1, 0)], 'cursor-1')
    t.app.loadMoreConversations()
    const more = t.api.conversationCalls.at(-1)
    t.realtime.latest.listener.onClosed(false)
    t.realtime.latest.ready([])
    t.api.conversationCalls.at(-1)?.resolve({ kind: 'loaded', entries: listing([entry(carol, 1, 2), entry(bob, 1, 0)]), nextCursor: 'cursor-2' })
    await settled()

    more?.resolve({ kind: 'loaded', entries: listing([entry(dave, 1, -5)]), nextCursor: null })
    await settled()

    expect(t.handles()).toEqual(['carol', 'bob'])
    expect(t.list().more).toBe('available')
  })

  it('置き換えの前に、利用者が取得し直した先頭の結果は、置き換えの前に届けば反映し、後に届けば捨てる', async () => {
    const t = setup()
    await t.signIn()
    // 最初の接続を確立できず、一覧の取得も、完了できなかった(C-23)。
    t.realtime.latest.listener.onClosed(false)
    t.api.conversationCalls.at(-1)?.resolve({ kind: 'failed' })
    await settled()
    expect(t.list().status).toBe('failed')

    t.app.retryConversationList()
    const retried = t.api.conversationCalls.at(-1)
    t.realtime.latest.ready([])
    t.api.conversationCalls.at(-1)?.resolve({ kind: 'loaded', entries: listing([entry(bob, 1, 0)]), nextCursor: null })
    await settled()
    retried?.resolve({ kind: 'loaded', entries: listing([entry(dave, 1, 5)]), nextCursor: 'cursor-x' })
    await settled()

    expect(t.handles()).toEqual(['bob'])
    expect(t.list().more).toBe('none')
  })

  it('一覧の取得と、続きの取得を、完了できなかったことの表示は、置き換えによって除かれる', async () => {
    const t = setup()
    await t.signInWithList([entry(bob, 1, 0)], 'cursor-1')
    t.app.loadMoreConversations()
    t.api.conversationCalls.at(-1)?.resolve({ kind: 'failed' })
    await settled()
    expect(t.list().more).toBe('failed')

    t.realtime.latest.listener.onClosed(false)
    t.realtime.latest.ready([])
    t.api.conversationCalls.at(-1)?.resolve({ kind: 'loaded', entries: listing([entry(bob, 1, 0)]), nextCursor: null })
    await settled()

    expect(t.list()).toEqual({ status: 'loaded', entries: [entry(bob, 1, 0)], more: 'none' })
  })
})
