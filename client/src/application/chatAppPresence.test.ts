import { describe, expect, it } from 'vitest'

import { ChatApp, RECONNECT_DELAYS_MS } from './chatApp'
import type { Presence, Profile } from './model'
import type { ConversationPresence } from './port/realtimeChannel'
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
} from './testPorts'

// 「プレゼンス」の振る舞い(C-34 と、改めた C-1)。
// テストの名前の PS-07 などは、受け入れ基準の番号、C-34 などは、振る舞いの規則の番号(chatApp.ts の先頭)である。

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
  const latest = () => realtime.latest.listener
  // 保持する内容を、相手の識別名ごとに読む(キーは、会話の識別子である。C-34。テストの識別子は、conv-alice-<相手>)。
  const presences = (): Record<string, Presence> =>
    Object.fromEntries([...app.getState().presences].map(([id, p]) => [id.replace('conv-alice-', ''), p]))

  async function signIn(user: Profile = alice): Promise<void> {
    if (app.getState().session.kind === 'checking') {
      app.start()
      auth.sessionCalls.at(-1)?.resolve({ kind: 'signedOut' })
      await settled()
    }
    app.login(`${user.handle}@example.com`, 'secret')
    auth.loginCalls.at(-1)?.resolve({ kind: 'completed', session: sessionOf(user) })
    await settled()
  }

  /** ログインし、知らせ(プレゼンスの一覧)を受け、一覧の先頭を取得し終えた状態にする。 */
  async function online(ready: ConversationPresence[], user: Profile = alice): Promise<void> {
    await signIn(user)
    realtime.latest.ready(ready)
    api.conversationCalls.at(-1)?.resolve({ kind: 'loaded', entries: listing([entry(bob, 1, 0)]), nextCursor: null })
    await settled()
  }

  return { app, auth, api, realtime, timer, latest, presences, signIn, online }
}

/** alice と、その識別名の相手との会話の、プレゼンス(会話の識別子で示す。PF-14)。 */
const online = (handle: string): ConversationPresence => ({
  conversationId: conversationWith({ handle, displayName: handle }),
  presence: 'online',
})
const offline = (handle: string): ConversationPresence => ({
  conversationId: conversationWith({ handle, displayName: handle }),
  presence: 'offline',
})

describe('プレゼンスの保持(C-34)', () => {
  it('PS-10: 知らせを受ける前は、どの相手のプレゼンスも、保持しない', async () => {
    const t = setup()
    await t.signIn()

    expect(t.app.getState().presences.size).toBe(0)
  })

  it('PS-07: 受信を開始すると、知らせの一覧で置き換える。一覧にない相手は、保持しない', async () => {
    const t = setup()
    await t.online([online('bob'), offline('carol')])

    expect(t.presences()).toEqual({ bob: 'online', carol: 'offline' })
  })

  it('PS-09: 配信で、その会話の識別子の分を、届いた通りに改める。一覧と会話にない相手の分も、保持する', async () => {
    const t = setup()
    await t.online([online('bob')])

    t.latest().onPresence(offline('bob'))
    t.latest().onPresence(online('dave'))

    expect(t.presences()).toEqual({ bob: 'offline', dave: 'online' })
  })

  it('PS-09: 知らせと、配信が、どの順で届いても、最後に届いたものに合う', async () => {
    const t = setup()
    await t.online([offline('bob')])

    t.latest().onPresence(online('bob'))
    t.latest().onPresence(offline('bob'))
    t.latest().onPresence(online('bob'))
    expect(t.presences()).toEqual({ bob: 'online' })

    t.latest().onPresence(offline('bob'))
    expect(t.presences()).toEqual({ bob: 'offline' })
  })

  it('同じ内容の配信と、知らせでは、状態を変えない', async () => {
    const t = setup()
    await t.online([online('bob')])
    const before = t.app.getState()

    t.latest().onPresence(online('bob'))

    expect(t.app.getState()).toBe(before)
  })

  it('PS-09: 別の会話を開いている場合も、開いていない場合も、反映する', async () => {
    const t = setup()
    await t.online([online('bob'), online('carol')])
    t.latest().onPresence(offline('bob'))
    expect(t.presences().bob).toBe('offline')

    t.app.findPeer('carol')
    t.api.peerCalls.at(-1)?.resolve(foundPeer(carol))
    await settled()
    t.app.openFoundPeer()
    t.latest().onPresence(online('bob'))

    expect(t.presences().bob).toBe('online')
  })

  it('一覧の取得、配信、会話を開く操作では、保持する内容を変えない', async () => {
    const t = setup()
    await t.online([online('bob')])
    const before = t.app.getState().presences

    t.latest().onMessage(delivery([alice, carol], message(2, carol)))
    t.app.openConversation(conversationWith(bob))
    t.app.loadMoreConversations()
    await settled()

    expect(t.app.getState().presences).toBe(before)
  })
})

describe('切断と復帰(C-34、PS-14)', () => {
  it('PS-14: 切断の間は、変えずに示し、再接続した接続の知らせで、置き換える', async () => {
    const t = setup()
    await t.online([online('bob'), online('carol'), offline('erin')])

    t.latest().onClosed(false)
    expect(t.app.getState().disconnected).toBe(true)
    expect(t.presences()).toEqual({ bob: 'online', carol: 'online', erin: 'offline' })

    // 切断中に、bob はオフラインに、dave は、会話が成立して、オンラインになった。carol は、一覧から外れた。
    t.realtime.latest.ready([offline('bob'), online('dave'), offline('erin')])

    expect(t.presences()).toEqual({ bob: 'offline', dave: 'online', erin: 'offline' })
  })

  it('PS-14、C-28: 前の接続からの通知は、捨てる', async () => {
    const t = setup()
    await t.online([online('bob')])
    const previous = t.latest()

    previous.onClosed(false)
    previous.onPresence(offline('bob'))
    previous.onReady(alice, [offline('bob')])

    expect(t.presences()).toEqual({ bob: 'online' })
  })

  it('PS-14: 知らせを受けられず、やり直す間も、保持する内容を示し続ける', async () => {
    const t = setup()
    await t.online([online('bob')])

    t.latest().onClosed(false)
    t.latest().onClosed(false)
    t.timer.advance(RECONNECT_DELAYS_MS[0] ?? 0)

    expect(t.presences()).toEqual({ bob: 'online' })
  })

  it('置き換えは、復帰の回を始める前に行う', async () => {
    const t = setup()
    await t.online([online('bob')])
    t.latest().onClosed(false)
    // 復帰の回の、一覧の取得を求めた時点の、保持する内容を覚える。
    let atCatchUp: Record<string, Presence> | null = null
    const list = t.api.listConversations.bind(t.api)
    t.api.listConversations = (sessionId, cursor) => {
      atCatchUp = t.presences()
      return list(sessionId, cursor)
    }

    t.realtime.latest.ready([offline('bob')])

    expect(atCatchUp).toEqual({ bob: 'offline' })
  })
})

describe('ログイン状態の終わり(C-1、RL-19、RL-20)', () => {
  it('ログアウトで、保持する内容を捨てる', async () => {
    const t = setup()
    await t.online([online('bob')])

    t.app.logout()
    t.auth.logoutCalls.at(-1)?.resolve({ kind: 'completed' })
    await settled()

    expect(t.app.getState().presences.size).toBe(0)
  })

  it('ログイン状態が無効になった接続の終わりで、保持する内容を捨てる', async () => {
    const t = setup()
    await t.online([online('bob')])

    t.latest().onClosed(true)

    expect(t.app.getState().presences.size).toBe(0)
  })

  it('次のログインでは、前の利用者の分を、持ち越さない', async () => {
    const t = setup()
    await t.online([online('bob')])
    t.latest().onClosed(true)

    await t.signIn(bob)

    expect(t.app.getState().presences.size).toBe(0)
  })
})
