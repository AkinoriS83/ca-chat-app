import { describe, expect, it } from 'vitest'

import { CATCH_UP_TIMEOUT_MS, CONNECT_TIMEOUT_MS, ChatApp, RECONNECT_DELAYS_MS, SEND_TIMEOUT_MS } from './chatApp'
import type { Conversation, Message, Profile, UserProfile } from './model'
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

// 「切断からの復帰」の振る舞い(C-28〜C-33 と、改めた C-1、C-2、C-6、C-10、C-11)。
// テストの名前の RC-01 などは、受け入れ基準の番号、C-28 などは、振る舞いの規則の番号(chatApp.ts の先頭)である。
// 一覧の置き換え(C-32、RC-12)は、chatAppList.test.ts にある。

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
  const conversation = (): Conversation => {
    const c = app.getState().conversation
    if (!c) {
      throw new Error('会話を、開いていない')
    }
    return c
  }
  const seqs = (): number[] => conversation().messages.map((m) => m.seq)
  const disconnected = (): boolean => app.getState().disconnected
  const latest = () => realtime.latest.listener

  /** ログインする(接続は、受信を開始していない)。 */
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

  /** ログインし、受信を開始し、一覧の先頭を取得し終えた状態にする。 */
  async function online(user: Profile = alice): Promise<void> {
    await signIn(user)
    realtime.latest.ready([])
    api.conversationCalls.at(-1)?.resolve({ kind: 'loaded', entries: listing([]), nextCursor: null })
    await settled()
  }

  /** 相手を特定して、会話を開く。 */
  async function open(peer: Profile): Promise<void> {
    app.findPeer(peer.handle)
    api.peerCalls.at(-1)?.resolve(foundPeer(peer))
    await settled()
    app.openFoundPeer()
  }

  /** 受信を開始した状態で、相手との会話を開き、履歴を、与えた結果で取得し終える。 */
  async function opened(peer: Profile, messages: Message[] = [], hasOlder = false): Promise<void> {
    await open(peer)
    api.historyCalls.at(-1)?.resolve({ kind: 'loaded', messages, hasOlder, conversation: null })
    await settled()
  }

  /** 回の一覧の取得を、空の一覧で終える。 */
  async function listCaughtUp(): Promise<void> {
    api.conversationCalls.at(-1)?.resolve({ kind: 'loaded', entries: listing([]), nextCursor: null })
    await settled()
  }

  return { app, auth, api, realtime, timer, conversation, seqs, disconnected, latest, signIn, online, open, opened, listCaughtUp }
}

/** 連番の範囲のメッセージ(bob から)。 */
function range(from: number, to: number, sender: UserProfile = bob): Message[] {
  const out: Message[] = []
  for (let seq = from; seq <= to; seq++) {
    out.push(message(seq, sender))
  }
  return out
}

describe('切断の検知と表示(C-28、RC-01、RC-03)', () => {
  it('RC-01: 受信を開始している端末の接続が切れると、切断の表示を示し、待たずに、接続を求める。示していた内容は、変わらない', async () => {
    const t = setup()
    await t.online()
    await t.opened(bob, [message(1, bob)])
    t.app.setDraft('書きかけ')
    t.app.send()
    const before = t.app.getState()

    t.latest().onClosed(false)

    expect(t.disconnected()).toBe(true)
    expect(t.realtime.connections).toHaveLength(2)
    expect(t.realtime.connections[1]?.sessionId).toBe('session-alice')
    const after = t.app.getState()
    expect(after.conversation).toEqual(before.conversation)
    expect(after.conversations).toEqual(before.conversations)
    // 確かめる操作は、行わない(受信を開始していた接続である)。
    expect(t.auth.sessionCalls).toHaveLength(1)
  })

  it('RC-01: 会話を開いていない場合も、切断の表示を示す', async () => {
    const t = setup()
    await t.online()

    t.latest().onClosed(false)

    expect(t.disconnected()).toBe(true)
    expect(t.app.getState().conversation).toBeNull()
  })

  it('RC-03: 最初の接続が、受信を開始する前に切れると、切断の表示を示し、待っていた一覧と履歴を取得し、確かめる操作を行って、待たずに接続を求める', async () => {
    const t = setup()
    await t.signIn()
    await t.open(bob)
    expect(t.api.historyCalls).toHaveLength(0)

    t.latest().onClosed(false)

    expect(t.disconnected()).toBe(true)
    expect(t.api.conversationCalls).toHaveLength(1)
    expect(t.api.historyCalls).toHaveLength(1)
    expect(t.auth.sessionCalls).toHaveLength(2)
    expect(t.realtime.connections).toHaveLength(2)
  })

  it('RC-03、C-29: 最初の接続が、10秒以内に受信を開始しなければ、その接続を閉じ、確立できなかった場合と同じに扱う', async () => {
    const t = setup()
    await t.signIn()

    t.timer.advance(CONNECT_TIMEOUT_MS - 1)
    expect(t.disconnected()).toBe(false)
    expect(t.realtime.connections).toHaveLength(1)

    t.timer.advance(1)
    expect(t.realtime.connections[0]?.closed).toBe(true)
    expect(t.disconnected()).toBe(true)
    expect(t.api.conversationCalls).toHaveLength(1)
    expect(t.realtime.connections).toHaveLength(2)

    // 閉じた接続から、後で通知が届いても、捨てる(C-28)。
    t.realtime.connections[0]?.ready([])
    expect(t.api.conversationCalls).toHaveLength(1)
  })

  it('RC-03: 終了コード 4401 で閉じられた場合は、切断の表示ではなく、ログインを求める画面を示す', async () => {
    for (const ready of [false, true]) {
      const t = setup()
      await t.signIn()
      if (ready) {
        t.realtime.latest.ready([])
      }

      t.latest().onClosed(true)

      expect(t.app.getState().session).toMatchObject({ kind: 'signedOut', notice: 'sessionEnded' })
      expect(t.disconnected()).toBe(false)
      expect(t.realtime.connections).toHaveLength(1)
      expect(t.timer.pending).toBe(0)
    }
  })
})

describe('再接続(C-29、RC-04)', () => {
  /** 切断中の、今の試みを、受信を開始する前に失敗させる。 */
  function failAttempt(t: ReturnType<typeof setup>): void {
    t.latest().onClosed(false)
  }

  it('失敗が続く間、表の時間を待って、試み続ける。6回を超えても、やめない', async () => {
    const t = setup()
    await t.online()
    t.latest().onClosed(false)
    expect(t.realtime.connections).toHaveLength(2)

    const expected = [1_000, 2_000, 4_000, 8_000, 16_000, 30_000, 30_000, 30_000]
    expect(RECONNECT_DELAYS_MS).toEqual(expected.slice(0, 6))
    for (const [i, delay] of expected.entries()) {
      failAttempt(t)
      const count = t.realtime.connections.length
      t.timer.advance(delay - 1)
      expect(t.realtime.connections, `${i + 1}回目の失敗の後`).toHaveLength(count)
      t.timer.advance(1)
      expect(t.realtime.connections, `${i + 1}回目の失敗の後`).toHaveLength(count + 1)
    }
    expect(t.disconnected()).toBe(true)
  })

  it('C-29: 試みから10秒以内に、受信を開始できなければ、失敗として数える', async () => {
    const t = setup()
    await t.online()
    t.latest().onClosed(false)

    t.timer.advance(CONNECT_TIMEOUT_MS)
    expect(t.realtime.connections[1]?.closed).toBe(true)
    expect(t.realtime.connections).toHaveLength(2)
    t.timer.advance(1_000)
    expect(t.realtime.connections).toHaveLength(3)
  })

  it('復帰する前に、再び切断した場合は、待たずには試みず、失敗として数える', async () => {
    const t = setup()
    await t.online()
    t.latest().onClosed(false)
    t.realtime.latest.ready([])

    t.latest().onClosed(false)

    expect(t.realtime.connections).toHaveLength(2)
    t.timer.advance(999)
    expect(t.realtime.connections).toHaveLength(2)
    t.timer.advance(1)
    expect(t.realtime.connections).toHaveLength(3)
    // 受信を開始した後の切断では、確かめる操作を行わない(ADR-035)。
    expect(t.auth.sessionCalls).toHaveLength(1)
  })

  it('復帰の後に、再び切断した場合は、待たずに試み、待つ時間は、表の最初から始まる', async () => {
    const t = setup()
    await t.online()
    t.latest().onClosed(false)
    failAttempt(t)
    t.timer.advance(1_000)
    failAttempt(t)
    t.timer.advance(2_000)
    t.realtime.latest.ready([])
    await t.listCaughtUp()
    expect(t.disconnected()).toBe(false)

    t.latest().onClosed(false)
    const count = t.realtime.connections.length
    failAttempt(t)
    t.timer.advance(1_000)

    expect(t.realtime.connections).toHaveLength(count + 1)
  })

  it('RC-D3: 次の試みを待っている間に、接続が切れても、数えず、待つ時間も延ばさない。待ち終えた時点で、接続を求める', async () => {
    const t = setup()
    await t.online()
    t.latest().onClosed(false)
    t.realtime.latest.ready([])
    // 回の取得を、完了できなかった。1秒を待つ。
    t.api.conversationCalls.at(-1)?.resolve({ kind: 'failed' })
    await settled()
    t.timer.advance(500)

    t.latest().onClosed(false)
    const count = t.realtime.connections.length
    t.timer.advance(499)
    expect(t.realtime.connections).toHaveLength(count)
    t.timer.advance(1)
    expect(t.realtime.connections).toHaveLength(count + 1)

    // 続けて失敗すると、2回目として数える(2秒)。
    failAttempt(t)
    t.timer.advance(1_999)
    expect(t.realtime.connections).toHaveLength(count + 1)
    t.timer.advance(1)
    expect(t.realtime.connections).toHaveLength(count + 2)
  })

  it('RC-07、C-28: 前の接続からの通知(ready、配信、切断)は、捨てる', async () => {
    const t = setup()
    await t.online()
    await t.opened(bob)
    const previous = t.latest()
    previous.onClosed(false)

    previous.onReady(alice, [])
    previous.onMessage(delivery([alice, bob], message(1, bob)))
    previous.onClosed(false)

    expect(t.seqs()).toEqual([])
    expect(t.realtime.connections).toHaveLength(2)
    expect(t.api.afterCalls).toHaveLength(0)
  })
})

describe('切断中に、ログイン状態が無効になった場合(C-29、RC-06)', () => {
  async function attemptFailed() {
    const t = setup()
    await t.online()
    await t.opened(bob, [message(1, bob)])
    t.app.setDraft('書きかけ')
    t.latest().onClosed(false)
    t.latest().onClosed(false)
    expect(t.auth.sessionCalls).toHaveLength(2)
    return t
  }

  it('試みが失敗した時点で、確かめる操作を行う。ログインしていなければ、再接続をやめ、ログインを求める画面を示す', async () => {
    const t = await attemptFailed()

    t.auth.sessionCalls.at(-1)?.resolve({ kind: 'signedOut' })
    await settled()

    expect(t.app.getState()).toMatchObject({ session: { kind: 'signedOut', notice: 'sessionEnded' }, disconnected: false, conversation: null })
    expect(t.timer.pending).toBe(0)
    t.timer.advance(60_000)
    expect(t.realtime.connections).toHaveLength(2)
  })

  it('識別子が、端末が保持するものと異なれば(同じブラウザでのログインし直し)、同じである', async () => {
    const t = await attemptFailed()

    t.auth.sessionCalls.at(-1)?.resolve({ kind: 'signedIn', session: { sessionId: 'session-other', user: alice } })
    await settled()

    expect(t.app.getState().session).toMatchObject({ kind: 'signedOut', notice: 'sessionEnded' })
    expect(t.timer.pending).toBe(0)
  })

  it('識別子が同じ場合と、確かめられなかった場合は、ログイン中のまま、試み続ける', async () => {
    for (const result of [{ kind: 'signedIn', session: sessionOf(alice) }, { kind: 'failed' }] as const) {
      const t = await attemptFailed()

      t.auth.sessionCalls.at(-1)?.resolve(result)
      await settled()
      t.timer.advance(1_000)

      expect(t.app.getState().session.kind).toBe('signedIn')
      expect(t.disconnected()).toBe(true)
      expect(t.realtime.connections).toHaveLength(3)
    }
  })

  it('ADR-035: 結果を待たずに、次の試みを行う。結果は、届いた時点で扱う', async () => {
    const t = await attemptFailed()
    t.timer.advance(1_000)
    expect(t.realtime.connections).toHaveLength(3)

    t.auth.sessionCalls.at(-1)?.resolve({ kind: 'signedOut' })
    await settled()

    expect(t.app.getState().session.kind).toBe('signedOut')
    expect(t.realtime.connections[2]?.closed).toBe(true)
  })

  it('復帰の取得が、認証の拒否を受けると、ログインを求める画面を示し、再接続をやめる', async () => {
    for (const reject of ['list', 'after'] as const) {
      const t = setup()
      await t.online()
      await t.opened(bob, [message(1, bob)])
      t.latest().onClosed(false)
      t.realtime.latest.ready([])

      const calls = reject === 'list' ? t.api.conversationCalls : t.api.afterCalls
      calls.at(-1)?.resolve({ kind: 'rejected', code: 'unauthenticated' })
      await settled()

      expect(t.app.getState().session).toMatchObject({ kind: 'signedOut', notice: 'sessionEnded' })
      expect(t.timer.pending).toBe(0)
    }
  })

  it('切断中に、ログアウトを完了した場合と、操作が認証の拒否を受けた場合も、再接続をやめる。待っていた試みは、行わない', async () => {
    for (const how of ['logout', 'rejected'] as const) {
      const t = await attemptFailed()
      if (how === 'logout') {
        t.app.logout()
        t.auth.logoutCalls.at(-1)?.resolve({ kind: 'completed' })
      } else {
        t.app.findPeer('carol')
        t.api.peerCalls.at(-1)?.resolve({ kind: 'rejected', code: 'unauthenticated' })
      }
      await settled()

      expect(t.app.getState().session.kind).toBe('signedOut')
      expect(t.timer.pending).toBe(0)
      t.timer.advance(60_000)
      expect(t.realtime.connections).toHaveLength(2)
      // 後から届いた、確かめる操作の結果は、捨てる。
      t.auth.sessionCalls[1]?.resolve({ kind: 'signedOut' })
      await settled()
      expect(t.app.getState().session).toMatchObject({ kind: 'signedOut', notice: how === 'logout' ? null : 'sessionEnded' })
    }
  })
})

describe('復帰の回(C-30、RC-05、RC-08、RC-09)', () => {
  /** bob との会話を開き(履歴 1〜3)、接続が切れ、新しい接続が受信を開始した状態にする。 */
  async function recovering(history: Message[] = range(1, 3)) {
    const t = setup()
    await t.online()
    await t.opened(bob, history)
    t.latest().onClosed(false)
    t.realtime.latest.ready([])
    return t
  }

  it('RC-05、C-30: 受信を開始すると、一覧と、開いている会話の取得を、同時に始める。両方を終えるまで、切断の表示を除かない', async () => {
    const t = await recovering()

    expect(t.api.conversationCalls.at(-1)?.request.cursor).toBeNull()
    expect(t.api.afterCalls.map((c) => c.request)).toEqual([{ sessionId: 'session-alice', target: targetOf(bob), after: 3 }])
    expect(t.disconnected()).toBe(true)

    await t.listCaughtUp()
    expect(t.disconnected()).toBe(true)

    t.api.afterCalls.at(-1)?.resolve({ kind: 'loaded', messages: [], hasNewer: false, conversation: null })
    await settled()
    expect(t.disconnected()).toBe(false)
    expect(t.timer.pending).toBe(0)
  })

  it('RC-08: 切断中のメッセージが、0件、50件、51件、101件の場合、取得は、1回、1回、2回、3回で、欠けも、重複もない', async () => {
    for (const [missed, reads] of [
      [0, 1],
      [50, 1],
      [51, 2],
      [101, 3],
    ] as const) {
      const t = await recovering()
      await t.listCaughtUp()
      const all = range(4, 3 + missed)
      let served = 0
      while (t.api.afterCalls.length > served) {
        const call = t.api.afterCalls[served]
        const page = all.filter((m) => m.seq > (call?.request.after ?? 0)).slice(0, 50)
        call?.resolve({ kind: 'loaded', messages: page, hasNewer: all.filter((m) => m.seq > (call.request.after ?? 0)).length > 50, conversation: null })
        served++
        await settled()
      }

      expect(t.api.afterCalls, `${missed}件`).toHaveLength(reads)
      expect(t.seqs()).toEqual(range(1, 3 + missed).map((m) => m.seq))
      expect(t.disconnected()).toBe(false)
    }
  })

  it('RC-08: 遡って示していたメッセージは、保たれる。最も古い連番と、遡る取得の状態は、変えない', async () => {
    const t = setup()
    await t.online()
    await t.opened(bob, range(51, 100), true)
    t.app.loadOlderMessages()
    t.api.historyCalls.at(-1)?.resolve({ kind: 'loaded', messages: range(1, 50), hasOlder: false, conversation: null })
    await settled()
    t.latest().onClosed(false)
    t.realtime.latest.ready([])
    await t.listCaughtUp()

    expect(t.api.afterCalls.at(-1)?.request.after).toBe(100)
    t.api.afterCalls.at(-1)?.resolve({ kind: 'loaded', messages: range(101, 102), hasNewer: false, conversation: null })
    await settled()

    expect(t.seqs()).toEqual(range(1, 102).map((m) => m.seq))
    expect(t.conversation().older).toBe('none')
  })

  it('RC-08: 回の途中に届いた配信は、すぐに示す。復帰の後の並びに、欠けも、重複もない', async () => {
    const t = await recovering()
    t.latest().onMessage(delivery([alice, bob], message(6, bob)))
    expect(t.seqs()).toEqual([1, 2, 3, 6])

    await t.listCaughtUp()
    t.api.afterCalls.at(-1)?.resolve({ kind: 'loaded', messages: range(4, 6), hasNewer: false, conversation: null })
    await settled()

    expect(t.seqs()).toEqual([1, 2, 3, 4, 5, 6])
  })

  it('RC-09、C-30: 切断中に完了した、その端末からの送信の前後のメッセージは、位置からの取得で補われる。同じ連番は、1通になる', async () => {
    const t = setup()
    await t.online()
    await t.opened(bob, range(1, 2))
    t.latest().onClosed(false)
    t.latest().onClosed(false)
    // 切断中に、送信が完了した(連番 4)。その前後に、bob が送っていた(3 と 5)。
    t.app.setDraft('sent while disconnected')
    t.app.send()
    t.api.sendCalls.at(-1)?.resolve({ kind: 'completed', message: message(4, alice, 'sent while disconnected', 'send-1') })
    await settled()
    expect(t.seqs()).toEqual([1, 2, 4])

    t.timer.advance(1_000)
    t.realtime.latest.ready([])
    await t.listCaughtUp()
    // 位置は、配信と、完了の応答では、進まない。
    expect(t.api.afterCalls.at(-1)?.request.after).toBe(2)
    t.api.afterCalls.at(-1)?.resolve({
      kind: 'loaded',
      messages: [message(3, bob), message(4, alice, 'sent while disconnected', 'send-1'), message(5, bob)],
      hasNewer: false,
      conversation: null,
    })
    await settled()

    expect(t.seqs()).toEqual([1, 2, 3, 4, 5])
  })

  it('C-30: 復帰の取得が、位置を進める。次の復帰は、前の復帰の末尾から求める', async () => {
    const t = await recovering()
    await t.listCaughtUp()
    t.api.afterCalls.at(-1)?.resolve({ kind: 'loaded', messages: range(4, 5), hasNewer: false, conversation: null })
    await settled()
    t.latest().onMessage(delivery([alice, bob], message(6, bob)))

    t.latest().onClosed(false)
    t.realtime.latest.ready([])

    expect(t.api.afterCalls.at(-1)?.request.after).toBe(5)
  })

  it('RC-05: 取得を完了できなかった場合は、表の時間を待って、接続を確立し直さずに、終えていない取得だけを、やり直す', async () => {
    const t = await recovering()
    const connections = t.realtime.connections.length
    await t.listCaughtUp()
    t.api.afterCalls.at(-1)?.resolve({ kind: 'failed' })
    await settled()
    expect(t.disconnected()).toBe(true)

    t.timer.advance(999)
    expect(t.api.afterCalls).toHaveLength(1)
    t.timer.advance(1)

    expect(t.api.afterCalls).toHaveLength(2)
    expect(t.api.conversationCalls).toHaveLength(2)
    expect(t.realtime.connections).toHaveLength(connections)
    t.api.afterCalls.at(-1)?.resolve({ kind: 'loaded', messages: [], hasNewer: false, conversation: null })
    await settled()
    expect(t.disconnected()).toBe(false)
  })

  it('RC-05、RC-D8: 取得ごとに、10秒以内に応答を得られなければ、完了できなかったものとする。遅れて届いた応答は、捨てる(C-30)', async () => {
    const t = await recovering()
    const late = t.api.afterCalls.at(-1)

    t.timer.advance(CATCH_UP_TIMEOUT_MS - 1)
    expect(t.timer.pending).toBeGreaterThan(0)
    t.timer.advance(1)
    // 回を捨て、1秒を待つ。一覧の取得も、捨てる。
    t.api.conversationCalls.at(-1)?.resolve({ kind: 'loaded', entries: listing([entry(carol, 1, 0)]), nextCursor: null })
    late?.resolve({ kind: 'loaded', messages: range(4, 4), hasNewer: false, conversation: null })
    await settled()
    expect(t.seqs()).toEqual([1, 2, 3])
    expect(t.app.getState().conversations.entries).toEqual([])

    t.timer.advance(1_000)
    expect(t.api.afterCalls).toHaveLength(2)
    expect(t.api.conversationCalls).toHaveLength(3)
  })

  it('C-30: 回を捨てても、終えた取得は、同じ接続の上では、やり直さない。接続を確立し直すと、2つとも行う', async () => {
    const t = await recovering()
    const lists = t.api.conversationCalls.length
    await t.listCaughtUp()
    t.api.afterCalls.at(-1)?.resolve({ kind: 'failed' })
    await settled()
    t.timer.advance(1_000)
    expect(t.api.conversationCalls).toHaveLength(lists)
    expect(t.api.afterCalls).toHaveLength(2)

    // 回の途中で、接続が切れ、確立し直す。
    t.latest().onClosed(false)
    t.timer.advance(2_000)
    t.realtime.latest.ready([])

    expect(t.api.conversationCalls).toHaveLength(lists + 1)
    expect(t.api.afterCalls).toHaveLength(3)
  })

  it('RC-11: 会話を開いていない端末は、一覧の取得だけで、復帰する', async () => {
    const t = setup()
    await t.online()
    t.latest().onClosed(false)
    t.realtime.latest.ready([])

    await t.listCaughtUp()

    expect(t.disconnected()).toBe(false)
    expect(t.api.afterCalls).toHaveLength(0)
    expect(t.api.historyCalls).toHaveLength(0)
  })
})

describe('復帰の取得の拒否と、最初の履歴の取得(C-30、RC-11)', () => {
  it('RC-11: 位置より後の取得が、認証の拒否のほかの拒否を受けると、やり直さず、理由を示し、切断の表示を除く。次の復帰で、消える', async () => {
    const t = setup()
    await t.online()
    await t.opened(bob, range(1, 3))
    t.latest().onClosed(false)
    t.realtime.latest.ready([])
    await t.listCaughtUp()

    t.api.afterCalls.at(-1)?.resolve({ kind: 'rejected', code: 'rate_limited' })
    await settled()

    expect(t.conversation().catchUpRejection).toBe('rate_limited')
    expect(t.conversation().history).toBe('loaded')
    expect(t.disconnected()).toBe(false)
    t.timer.advance(60_000)
    expect(t.api.afterCalls).toHaveLength(1)

    t.latest().onClosed(false)
    t.realtime.latest.ready([])
    expect(t.conversation().catchUpRejection).toBeNull()
  })

  it('RC-11: 一覧の取得が、認証の拒否のほかの拒否を受けると、先頭の取得の失敗と同じ表示にして、終えたものとする', async () => {
    const t = setup()
    await t.online()
    t.latest().onClosed(false)
    t.realtime.latest.ready([])

    t.api.conversationCalls.at(-1)?.resolve({ kind: 'rejected', code: 'other' })
    await settled()

    expect(t.app.getState().conversations.status).toBe('failed')
    expect(t.disconnected()).toBe(false)
  })

  it('RC-11: 最初の履歴の取得を完了できていなかった会話は、最新の1回分を取得する。それより前の取得の結果は、捨てる', async () => {
    const t = setup()
    await t.online()
    await t.open(bob)
    const first = t.api.historyCalls.at(-1)
    t.latest().onClosed(false)
    t.realtime.latest.ready([])

    expect(t.api.historyCalls).toHaveLength(2)
    expect(t.api.historyCalls.at(-1)?.request.before).toBeNull()
    expect(t.api.afterCalls).toHaveLength(0)
    first?.resolve({ kind: 'loaded', messages: [message(1, bob, 'stale')], hasOlder: false, conversation: null })
    await settled()
    expect(t.conversation().history).toBe('loading')

    await t.listCaughtUp()
    t.api.historyCalls.at(-1)?.resolve({ kind: 'loaded', messages: range(1, 50), hasOlder: true, conversation: null })
    await settled()

    expect(t.conversation()).toMatchObject({ history: 'loaded', older: 'available' })
    expect(t.seqs()).toHaveLength(50)
    expect(t.disconnected()).toBe(false)
  })

  it('RC-11: 履歴の取得に失敗していた会話も、最新の1回分を取得する。拒否された場合は、履歴の取得の拒否と同じ表示にして、終えたものとする', async () => {
    const t = setup()
    await t.online()
    await t.open(bob)
    t.api.historyCalls.at(-1)?.resolve({ kind: 'failed' })
    await settled()
    t.latest().onClosed(false)
    t.realtime.latest.ready([])
    expect(t.conversation().history).toBe('loading')
    await t.listCaughtUp()

    t.api.historyCalls.at(-1)?.resolve({ kind: 'rejected', code: 'not_found' })
    await settled()

    expect(t.conversation()).toMatchObject({ history: 'failed', historyRejection: 'not_found' })
    expect(t.disconnected()).toBe(false)
  })

  it('RC-11: 遡る取得を完了できなかったことの表示は、復帰によって変わらない', async () => {
    const t = setup()
    await t.online()
    await t.opened(bob, range(51, 100), true)
    t.app.loadOlderMessages()
    t.api.historyCalls.at(-1)?.resolve({ kind: 'failed' })
    await settled()
    t.latest().onClosed(false)
    t.realtime.latest.ready([])
    await t.listCaughtUp()
    t.api.afterCalls.at(-1)?.resolve({ kind: 'loaded', messages: [], hasNewer: false, conversation: null })
    await settled()

    expect(t.conversation().older).toBe('failed')
    expect(t.api.historyCalls).toHaveLength(2)
  })

  it('C-30: 最初の履歴の取得を対象にした回を捨て、接続が保たれている場合は、取得中の表示のまま、次の回が取得する', async () => {
    const t = setup()
    await t.online()
    await t.open(bob)
    t.latest().onClosed(false)
    t.realtime.latest.ready([])
    await t.listCaughtUp()

    t.api.historyCalls.at(-1)?.resolve({ kind: 'failed' })
    await settled()
    expect(t.conversation().history).toBe('loading')
    const calls = t.api.historyCalls.length

    t.timer.advance(1_000)
    expect(t.api.historyCalls).toHaveLength(calls + 1)
    t.api.historyCalls.at(-1)?.resolve({ kind: 'loaded', messages: [], hasOlder: false, conversation: null })
    await settled()
    expect(t.conversation().history).toBe('loaded')
    expect(t.disconnected()).toBe(false)
  })

  it('C-30: 回を捨てた後に、接続が切れた場合は、その時点で、利用者の操作として取得し、完了できなければ、そのことを示す', async () => {
    const t = setup()
    await t.online()
    await t.open(bob)
    t.latest().onClosed(false)
    t.realtime.latest.ready([])
    t.api.historyCalls.at(-1)?.resolve({ kind: 'failed' })
    await settled()
    const calls = t.api.historyCalls.length

    t.latest().onClosed(false)

    expect(t.api.historyCalls).toHaveLength(calls + 1)
    t.api.historyCalls.at(-1)?.resolve({ kind: 'failed' })
    await settled()
    expect(t.conversation().history).toBe('failed')
  })

  it('C-30: 接続が切れたために回を捨てた場合は、切れた時点で取得する', async () => {
    const t = setup()
    await t.online()
    await t.open(bob)
    t.latest().onClosed(false)
    t.realtime.latest.ready([])
    const calls = t.api.historyCalls.length

    t.latest().onClosed(false)

    expect(t.api.historyCalls).toHaveLength(calls + 1)
    expect(t.conversation().history).toBe('loading')
  })

  /** 最初の履歴の取得を、完了できていない会話に、配信(連番5)が示されている状態にする。接続は、保たれている。 */
  async function shownWithoutHistory(t: ReturnType<typeof setup>): Promise<void> {
    await t.online()
    await t.open(bob)
    t.api.historyCalls.at(-1)?.resolve({ kind: 'failed' })
    await settled()
    t.latest().onMessage(delivery([alice, bob], message(5, bob)))
    expect(t.seqs()).toEqual([5])
  }

  it('RC-11、C-2: 履歴を取得できていない会話に、配信が示されていて、切断中に、1回分を超えて保管された場合も、復帰の後の並びに、欠けが残らない', async () => {
    const t = setup()
    await shownWithoutHistory(t)

    // 切断中に、連番6〜105が保管された。復帰の取得は、最新の1回分(56〜105)を返す。
    t.latest().onClosed(false)
    t.realtime.latest.ready([])
    await t.listCaughtUp()
    // 取得の途中に、新しい接続に届いた配信は、取得した1回分より新しく、保つ。
    t.latest().onMessage(delivery([alice, bob], message(106, bob)))
    t.api.historyCalls.at(-1)?.resolve({ kind: 'loaded', messages: range(56, 105), hasOlder: true, conversation: null })
    await settled()

    // 取得した1回分より古い、示していたメッセージ(連番5)は、捨てる。6〜55 が欠けた並びを、示さない。
    expect(t.seqs()).toEqual(range(56, 106).map((m) => m.seq))
    expect(t.disconnected()).toBe(false)
    // 捨てた分は、遡る取得で読める。
    expect(t.conversation().older).toBe('available')
    t.app.loadOlderMessages()
    expect(t.api.historyCalls.at(-1)?.request.before).toBe(56)
  })

  it('C-2: 切断中に、利用者が取得し直した場合も、欠けが残らない。次の復帰は、取得した1回分の末尾から求める', async () => {
    const t = setup()
    await shownWithoutHistory(t)
    t.latest().onClosed(false)
    t.latest().onClosed(false)

    t.app.retryHistory()
    t.api.historyCalls.at(-1)?.resolve({ kind: 'loaded', messages: range(56, 105), hasOlder: true, conversation: null })
    await settled()
    expect(t.seqs()).toEqual(range(56, 105).map((m) => m.seq))

    t.timer.advance(1_000)
    t.realtime.latest.ready([])
    expect(t.api.afterCalls.at(-1)?.request.after).toBe(105)
  })

  it('C-2: 取得した1回分が空の場合は、届いていたメッセージを、捨てない', async () => {
    const t = setup()
    await t.online()
    await t.open(bob)
    // 履歴の読み取りの後に、最初のメッセージが保管され、応答より先に、配信で届いた。
    t.latest().onMessage(delivery([alice, bob], message(1, bob)))

    t.api.historyCalls.at(-1)?.resolve({ kind: 'loaded', messages: [], hasOlder: false, conversation: null })
    await settled()

    expect(t.seqs()).toEqual([1])
  })
})

describe('復帰の途中で、別の会話を開く(C-31、RC-11)', () => {
  it('回の途中で開くと、前の会話の取得を中断し、開いた会話は、利用者の操作として取得する。一覧の取得を終えた時点で、復帰する', async () => {
    const t = setup()
    await t.online()
    await t.opened(bob, range(1, 3))
    t.latest().onClosed(false)
    t.realtime.latest.ready([])
    const previous = t.api.afterCalls.at(-1)

    await t.open(carol)
    expect(t.api.historyCalls.at(-1)?.request).toEqual({ sessionId: 'session-alice', target: targetOf(carol), before: null })
    // 前の会話の応答は、捨て、続きを求めない。
    previous?.resolve({ kind: 'loaded', messages: range(4, 53), hasNewer: true, conversation: null })
    await settled()
    expect(t.api.afterCalls).toHaveLength(1)
    expect(t.conversation().messages).toEqual([])
    expect(t.disconnected()).toBe(true)
    expect(t.api.conversationCalls.at(-1)?.request.cursor).toBeNull()

    t.timer.advance(CATCH_UP_TIMEOUT_MS - 1)
    await t.listCaughtUp()
    expect(t.disconnected()).toBe(false)
    // 前の会話の取得の、10秒の計測も、やめている。
    expect(t.timer.pending).toBe(0)

    // 開いた会話の取得は、利用者の操作である。完了できなければ、そのことを示し、やり直せる。
    t.api.historyCalls.at(-1)?.resolve({ kind: 'failed' })
    await settled()
    expect(t.conversation().history).toBe('failed')
    t.app.retryHistory()
    expect(t.api.historyCalls.at(-1)?.request.target).toEqual(targetOf(carol))
  })

  it('回を捨てて、待っている間に開くと、一覧を終えていれば、その時点で復帰する', async () => {
    const t = setup()
    await t.online()
    await t.opened(bob, range(1, 3))
    t.latest().onClosed(false)
    t.realtime.latest.ready([])
    await t.listCaughtUp()
    t.api.afterCalls.at(-1)?.resolve({ kind: 'failed' })
    await settled()
    expect(t.disconnected()).toBe(true)

    await t.open(carol)

    expect(t.disconnected()).toBe(false)
    expect(t.timer.pending).toBe(0)
    t.timer.advance(60_000)
    expect(t.api.afterCalls).toHaveLength(1)
  })

  it('受信を開始する前(切断中)に開いた会話は、次に受信を開始したときに、復帰の取得の対象とする', async () => {
    const t = setup()
    await t.online()
    t.latest().onClosed(false)

    await t.open(bob)
    expect(t.api.historyCalls).toHaveLength(0)
    t.realtime.latest.ready([])

    expect(t.api.historyCalls).toHaveLength(1)
    await t.listCaughtUp()
    expect(t.disconnected()).toBe(true)
    t.api.historyCalls.at(-1)?.resolve({ kind: 'loaded', messages: [], hasOlder: false, conversation: null })
    await settled()
    expect(t.disconnected()).toBe(false)
  })
})

describe('送信の対応付け(C-6、RC-10、RC-14)', () => {
  /** bob との会話で、送信できなかったメッセージ(send-1)を持ち、接続が切れ、受信を開始した状態にする。 */
  async function failedThenRecovering() {
    const t = setup()
    await t.online()
    await t.opened(bob, range(1, 2))
    t.latest().onClosed(false)
    t.app.setDraft('maybe stored')
    t.app.send()
    t.timer.advance(SEND_TIMEOUT_MS)
    expect(t.conversation().outgoing).toEqual([{ sendId: 'send-1', body: 'maybe stored', status: 'failed' }])
    return t
  }

  it('RC-10: 保管されていた送信は、復帰の後、完了したメッセージとして1通だけ示し、送信できなかったメッセージとしては示さない', async () => {
    const t = await failedThenRecovering()
    // 切断中の試みは、受信を開始していない(待っている)。
    t.timer.advance(60_000)
    t.realtime.latest.ready([])
    await t.listCaughtUp()

    t.api.afterCalls.at(-1)?.resolve({ kind: 'loaded', messages: [message(3, alice, 'maybe stored', 'send-1')], hasNewer: false, conversation: null })
    await settled()

    expect(t.seqs()).toEqual([1, 2, 3])
    expect(t.conversation().outgoing).toEqual([])
    expect(t.api.sendCalls).toHaveLength(1)
  })

  it('RC-10: 本文が同じで、識別子が異なる送信と、送信者が相手である場合は、完了としない', async () => {
    const t = await failedThenRecovering()
    t.timer.advance(60_000)
    t.realtime.latest.ready([])
    await t.listCaughtUp()

    t.api.afterCalls.at(-1)?.resolve({
      kind: 'loaded',
      messages: [message(3, alice, 'maybe stored', 'another'), message(4, bob, 'maybe stored', 'send-1')],
      hasNewer: false,
      conversation: null,
    })
    await settled()

    expect(t.conversation().outgoing).toEqual([{ sendId: 'send-1', body: 'maybe stored', status: 'failed' }])
  })

  it('RC-10、RC-14: 保管されていなかった場合は、送信できなかったメッセージのまま残り、自動では送られない。送り直すと、同じ識別子で送る', async () => {
    const t = await failedThenRecovering()
    t.timer.advance(60_000)
    t.realtime.latest.ready([])
    await t.listCaughtUp()
    t.api.afterCalls.at(-1)?.resolve({ kind: 'loaded', messages: [], hasNewer: false, conversation: null })
    await settled()

    expect(t.disconnected()).toBe(false)
    expect(t.conversation().outgoing).toEqual([{ sendId: 'send-1', body: 'maybe stored', status: 'failed' }])
    expect(t.api.sendCalls).toHaveLength(1)

    t.app.resend('send-1')
    expect(t.api.sendCalls.at(-1)?.request.sendId).toBe('send-1')
  })

  it('RC-10: 会話を開き直したときの履歴と、遡る取得で分かった場合も、完了とする', async () => {
    for (const via of ['history', 'older'] as const) {
      const t = setup()
      await t.online()
      await t.opened(bob, range(2, 51), true)
      t.app.setDraft('maybe stored')
      t.app.send()
      t.api.sendCalls.at(-1)?.resolve({ kind: 'failed' })
      await settled()

      if (via === 'history') {
        await t.open(carol)
        await t.open(bob)
        t.api.historyCalls.at(-1)?.resolve({ kind: 'loaded', messages: [message(52, alice, 'maybe stored', 'send-1')], hasOlder: true, conversation: null })
      } else {
        t.app.loadOlderMessages()
        t.api.historyCalls.at(-1)?.resolve({ kind: 'loaded', messages: [message(1, alice, 'maybe stored', 'send-1')], hasOlder: false, conversation: null })
      }
      await settled()

      expect(t.conversation().outgoing, via).toEqual([])
    }
  })

  it('RC-14: 切断中に、届いた送信には完了を示し、届かなかった送信は、送信できなかったメッセージとして示す', async () => {
    const t = setup()
    await t.online()
    await t.opened(bob)
    t.latest().onClosed(false)

    t.app.setDraft('reached')
    t.app.send()
    t.app.setDraft('lost')
    t.app.send()
    t.api.sendCalls[0]?.resolve({ kind: 'completed', message: message(1, alice, 'reached', 'send-1') })
    t.api.sendCalls[1]?.resolve({ kind: 'failed' })
    await settled()

    expect(t.seqs()).toEqual([1])
    expect(t.conversation().outgoing).toEqual([{ sendId: 'send-2', body: 'lost', status: 'failed' }])
  })

  it('RC-14: 切断中に完了できなかった、遡る取得と、一覧の続きの取得は、復帰の後に、自動では行わない', async () => {
    const t = setup()
    await t.signIn()
    t.realtime.latest.ready([])
    t.api.conversationCalls.at(-1)?.resolve({ kind: 'loaded', entries: listing([entry(bob, 1, 0)]), nextCursor: 'cursor-1' })
    await settled()
    await t.opened(bob, range(51, 100), true)
    t.latest().onClosed(false)
    t.app.loadOlderMessages()
    t.api.historyCalls.at(-1)?.resolve({ kind: 'failed' })
    t.app.loadMoreConversations()
    t.api.conversationCalls.at(-1)?.resolve({ kind: 'failed' })
    await settled()
    const histories = t.api.historyCalls.length
    const lists = t.api.conversationCalls.length

    t.realtime.latest.ready([])
    t.api.conversationCalls.at(-1)?.resolve({ kind: 'loaded', entries: listing([entry(bob, 1, 0)]), nextCursor: 'cursor-1' })
    t.api.afterCalls.at(-1)?.resolve({ kind: 'loaded', messages: [], hasNewer: false, conversation: null })
    await settled()

    expect(t.disconnected()).toBe(false)
    expect(t.api.historyCalls).toHaveLength(histories)
    // 回の一覧の取得(先頭)の1件だけが、加わる。
    expect(t.api.conversationCalls).toHaveLength(lists + 1)
    expect(t.api.conversationCalls.at(-1)?.request.cursor).toBeNull()
    expect(t.conversation().older).toBe('failed')
  })
})

describe('会話ごとに保つ内容(C-33、RC-15、RC-16、RC-17)', () => {
  it('RC-15: 本文と、送信できなかったメッセージは、切り替えて戻ると示され、送り直せる。切り替えた先には示されず、送られない', async () => {
    const t = setup()
    await t.online()
    await t.opened(bob)
    t.app.setDraft('failed body')
    t.app.send()
    t.api.sendCalls.at(-1)?.resolve({ kind: 'failed' })
    await settled()
    t.app.setDraft('draft for bob')

    await t.opened(carol)
    expect(t.conversation()).toMatchObject({ ref: refOf(carol), draft: '', outgoing: [], rejection: null })
    t.app.send()
    expect(t.api.sendCalls).toHaveLength(1)

    await t.opened(bob, [message(1, bob)])
    expect(t.conversation()).toMatchObject({
      draft: 'draft for bob',
      outgoing: [{ sendId: 'send-1', body: 'failed body', status: 'failed' }],
    })
    // 示していたメッセージは、保たれず、最新の1回分から示される。
    expect(t.seqs()).toEqual([1])
    t.app.resend('send-1')
    expect(t.api.sendCalls.at(-1)?.request).toMatchObject({ target: targetOf(bob), sendId: 'send-1', body: 'failed body' })
  })

  it('RC-16: 結果を待つ間に切り替えた後に、完了が届くと、送信中のメッセージを除く。戻ると、履歴として1通だけ示される', async () => {
    const t = setup()
    await t.online()
    await t.opened(bob)
    t.app.setDraft('to bob')
    t.app.send()
    await t.opened(carol)

    t.api.sendCalls.at(-1)?.resolve({ kind: 'completed', message: message(1, alice, 'to bob', 'send-1') })
    await settled()
    expect(t.conversation().messages).toEqual([])
    expect(t.timer.pending).toBe(0)

    await t.opened(bob, [message(1, alice, 'to bob', 'send-1')])
    expect(t.seqs()).toEqual([1])
    expect(t.conversation().outgoing).toEqual([])
  })

  it('RC-16: 拒否が届くと、戻ったときに、理由を示し、本文を入力欄に示す', async () => {
    const t = setup()
    await t.online()
    await t.opened(bob)
    t.app.setDraft('too long')
    t.app.send()
    await t.opened(carol)

    t.api.sendCalls.at(-1)?.resolve({ kind: 'rejected', code: 'invalid_body' })
    await settled()
    expect(t.conversation()).toMatchObject({ ref: refOf(carol), draft: '', rejection: null })

    await t.opened(bob)
    expect(t.conversation()).toMatchObject({ draft: 'too long', rejection: 'invalid_body', outgoing: [] })
  })

  it('RC-16: 完了できなかった場合と、時間切れは、戻ったときに、送信できなかったメッセージとして示し、送り直せる', async () => {
    for (const how of ['failed', 'timeout'] as const) {
      const t = setup()
      await t.online()
      await t.opened(bob)
      t.app.setDraft('lost')
      t.app.send()
      await t.opened(carol)

      if (how === 'failed') {
        t.api.sendCalls.at(-1)?.resolve({ kind: 'failed' })
        await settled()
      } else {
        t.timer.advance(SEND_TIMEOUT_MS)
      }
      expect(t.conversation().outgoing).toEqual([])

      await t.opened(bob)
      expect(t.conversation().outgoing, how).toEqual([{ sendId: 'send-1', body: 'lost', status: 'failed' }])
    }
  })

  it('C-6: 開いていない会話への、自分の配信が、保っている送信と一致すれば、その送信を除く', async () => {
    const t = setup()
    await t.online()
    await t.opened(bob)
    t.app.setDraft('to bob')
    t.app.send()
    await t.opened(carol)

    t.latest().onMessage(delivery([alice, bob], message(1, alice, 'to bob'), 'send-1'))
    // 完了の応答は、後から届いても、送信中のメッセージがないため、捨てる(C-10)。
    t.api.sendCalls.at(-1)?.resolve({ kind: 'completed', message: message(1, alice, 'to bob', 'send-1') })
    await settled()

    await t.opened(bob, [message(1, alice, 'to bob', 'send-1')])
    expect(t.conversation().outgoing).toEqual([])
    expect(t.timer.pending).toBe(0)
  })

  it('RC-17: ログアウト、認証の拒否、別の利用者としてのログインし直しの後は、同じ相手を開いても、示さない', async () => {
    for (const how of ['logout', 'rejected', 'relogin'] as const) {
      const t = setup()
      await t.online()
      await t.opened(bob)
      t.app.setDraft('secret draft')
      t.app.send()
      t.app.setDraft('another draft')
      await t.opened(carol)

      if (how === 'logout') {
        t.app.logout()
        t.auth.logoutCalls.at(-1)?.resolve({ kind: 'completed' })
      } else if (how === 'rejected') {
        t.app.findPeer('dave')
        t.api.peerCalls.at(-1)?.resolve({ kind: 'rejected', code: 'unauthenticated' })
      } else {
        t.latest().onClosed(true)
      }
      await settled()
      // 前の送信の結果が、後から届いても、捨てる。
      t.api.sendCalls[0]?.resolve({ kind: 'rejected', code: 'invalid_body' })
      await settled()

      await t.online(how === 'relogin' ? carol : alice)
      await t.opened(bob)
      expect(t.conversation(), how).toMatchObject({ draft: '', outgoing: [], rejection: null })
    }
  })
})
