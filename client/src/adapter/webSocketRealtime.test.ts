// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import type { Profile } from '../application/model'
import type { ConversationPresence, RealtimeListener } from '../application/port/realtimeChannel'
import { SILENCE_LIMIT_MS, WebSocketRealtime } from './webSocketRealtime'

/** ブラウザの WebSocket の、テスト用の代わり。 */
class FakeWebSocket extends EventTarget {
  static instances: FakeWebSocket[] = []
  static failOnConstruct = false

  readonly url: string
  closeCalls = 0
  sent: unknown[] = []

  constructor(url: string) {
    super()
    if (FakeWebSocket.failOnConstruct) {
      throw new DOMException('invalid url', 'SyntaxError')
    }
    this.url = url
    FakeWebSocket.instances.push(this)
  }

  send(data: unknown): void {
    this.sent.push(data)
  }

  close(): void {
    this.closeCalls++
  }

  receive(data: unknown): void {
    this.dispatchEvent(new MessageEvent('message', { data }))
  }

  serverClose(code = 1006): void {
    this.dispatchEvent(new CloseEvent('close', { code }))
  }
}

function recordingListener() {
  const events: unknown[] = []
  /** 受信の開始の通知が運んだ、プレゼンスの一覧。通知ごとに1つ。 */
  const readies: ConversationPresence[][] = []
  /** 受信の開始の通知が運んだ、本人のプロフィール。通知ごとに1つ。 */
  const selves: Profile[] = []
  const listener: RealtimeListener = {
    onReady: (self, presences) => {
      selves.push(self)
      readies.push(presences)
      events.push('ready')
    },
    onMessage: (delivered) => events.push(delivered),
    onPresence: (presence) => events.push({ presence }),
    onProfile: (change) => events.push({ profile: change }),
    onClosed: (sessionEnded) => events.push(sessionEnded ? 'session-ended' : 'closed'),
  }
  return { events, readies, selves, listener }
}

const conversationId = 'c0a1b2c3-d4e5-4f60-8172-839405162738'

const wireMessage = {
  conversationId,
  own: false,
  seq: 3,
  sendId: 'send-1',
  body: 'hello',
  sentAt: '2026-11-21T03:04:05.123456Z',
}

/** 届ける相手(自分)から見た、会話の相手のプロフィール。 */
const wirePeer = { handle: 'bob', displayName: 'Bob', revision: 2, extra: 'ignored' }

/** 知らせが運ぶ、本人のプロフィール。 */
const wireSelf = { handle: 'alice', displayName: 'Alice', revision: 1 }

const ready = JSON.stringify({ type: 'ready', self: wireSelf })

describe('WebSocketRealtime', () => {
  beforeEach(() => {
    FakeWebSocket.instances = []
    FakeWebSocket.failOnConstruct = false
    vi.stubGlobal('WebSocket', FakeWebSocket)
  })

  function connect(sessionId = 'session-1') {
    const { events, readies, selves, listener } = recordingListener()
    const connection = new WebSocketRealtime().connect(sessionId, listener)
    const socket = FakeWebSocket.instances.at(-1)
    if (!socket) {
      throw new Error('WebSocket が、作られていない')
    }
    return { events, readies, selves, connection, socket }
  }

  // ADR-040、PS-10: 知らせの、プレゼンスの一覧と、プレゼンスの配信。
  describe('プレゼンス', () => {
    it('知らせのプレゼンスの一覧を、受信の開始の通知に渡す。会話の識別子と、プレゼンスだけを写す(PF-14)', () => {
      const { readies, socket } = connect()

      socket.receive(
        JSON.stringify({
          type: 'ready',
          self: wireSelf,
          presences: [
            { conversationId: 'conv-1', online: true, extra: 'ignored' },
            { conversationId: 'conv-2', online: false },
          ],
        }),
      )

      expect(readies).toEqual([
        [
          { conversationId: 'conv-1', presence: 'online' },
          { conversationId: 'conv-2', presence: 'offline' },
        ],
      ])
    })

    it('一覧の、形式に合わない要素は除き、受信の開始は、通知する', () => {
      const { events, readies, socket } = connect()

      socket.receive(
        JSON.stringify({
          type: 'ready',
          self: wireSelf,
          presences: [
            { conversationId: 'conv-1', online: 'yes' },
            { online: true },
            // 識別名で示すもの(以前の形式)は、形式に合わない。
            { handle: 'bob', online: true },
            { conversationId: '', online: true },
            null,
            'carol',
            { conversationId: 'conv-4', online: true },
          ],
        }),
      )

      expect(events).toEqual(['ready'])
      expect(readies).toEqual([[{ conversationId: 'conv-4', presence: 'online' }]])
    })

    it('一覧が、配列でなければ、空として、受信の開始を通知する', () => {
      for (const presences of [undefined, null, { conversationId: 'conv-1', online: true }, 'bob']) {
        const { readies, socket } = connect()

        socket.receive(JSON.stringify({ type: 'ready', self: wireSelf, presences }))

        expect(readies).toEqual([[]])
      }
    })

    it('プレゼンスの配信を、通知する。形式に合わないものは、捨てる', () => {
      const { events, socket } = connect()
      socket.receive(ready)

      socket.receive(JSON.stringify({ type: 'presence', presence: { conversationId: 'conv-1', online: false } }))
      socket.receive(JSON.stringify({ type: 'presence', presence: { conversationId: 'conv-1' } }))
      socket.receive(JSON.stringify({ type: 'presence', presence: { conversationId: 1, online: true } }))
      socket.receive(JSON.stringify({ type: 'presence', presence: { handle: 'bob', online: true } }))
      socket.receive(JSON.stringify({ type: 'presence' }))
      socket.receive(JSON.stringify({ type: 'presence', presence: { conversationId: 'conv-2', online: true } }))

      expect(events).toEqual([
        'ready',
        { presence: { conversationId: 'conv-1', presence: 'offline' } },
        { presence: { conversationId: 'conv-2', presence: 'online' } },
      ])
    })
  })

  // ADR-049、DD-23: プロフィールの変更の配信。会話の識別子を持たないものが、本人のプロフィールである。
  describe('プロフィールの変更', () => {
    it('配信を、通知する。会話の識別子を持たないものは、本人のプロフィールとして通知する', () => {
      const { events, socket } = connect()
      socket.receive(ready)

      socket.receive(JSON.stringify({ type: 'profile', profile: { ...wireSelf, revision: 2 } }))
      socket.receive(JSON.stringify({ type: 'profile', conversationId, profile: wirePeer }))

      expect(events).toEqual([
        'ready',
        { profile: { conversationId: null, profile: { handle: 'alice', displayName: 'Alice', revision: 2 } } },
        { profile: { conversationId, profile: { handle: 'bob', displayName: 'Bob', revision: 2 } } },
      ])
    })

    it('形式に合わない配信は、捨てる', () => {
      const { events, socket } = connect()
      socket.receive(ready)

      for (const event of [
        { type: 'profile' },
        { type: 'profile', profile: null },
        { type: 'profile', profile: { handle: 'bob', displayName: 'Bob' } },
        { type: 'profile', profile: { ...wirePeer, revision: -1 } },
        { type: 'profile', profile: { ...wirePeer, displayName: 1 } },
        { type: 'profile', conversationId: 1, profile: wirePeer },
        { type: 'profile', conversationId: '', profile: wirePeer },
      ]) {
        socket.receive(JSON.stringify(event))
      }

      expect(events).toEqual(['ready'])
    })
  })

  it('接続先を、表示中のページのオリジンから作り、ログイン状態の識別子を、クエリで添える', () => {
    const { socket } = connect()

    expect(socket.url).toBe(`ws://${location.host}/api/realtime?session=session-1`)
    expect(location.host).not.toBe('')
  })

  it('ログイン状態の識別子を、クエリの値として符号化する', () => {
    const { socket } = connect('a&session=b c')

    expect(socket.url).toBe(`ws://${location.host}/api/realtime?session=a%26session%3Db%20c`)
  })

  // ADR-049、C-42: 知らせは、本人のプロフィールを運ぶ。
  it('知らせの、本人のプロフィールを、受信の開始の通知に渡す。持たない知らせは、捨てる(受信の開始を通知しない)', () => {
    const { events, selves, socket } = connect()

    for (const self of [undefined, null, { handle: 'alice', displayName: 'Alice' }, { ...wireSelf, revision: 0 }]) {
      socket.receive(JSON.stringify({ type: 'ready', self, presences: [] }))
    }
    expect(events).toEqual([])

    socket.receive(JSON.stringify({ type: 'ready', self: { ...wireSelf, extra: 'ignored' }, presences: [] }))
    expect(events).toEqual(['ready'])
    expect(selves).toEqual([{ handle: 'alice', displayName: 'Alice', revision: 1 }])
  })

  it('ready と、メッセージの配信を、通知する', () => {
    const { events, socket } = connect()

    socket.receive(ready)
    socket.receive(JSON.stringify({ type: 'message', message: wireMessage, peer: wirePeer }))

    expect(events).toEqual([
      'ready',
      {
        // 相手は、番号を持つプロフィールで運ぶ(ADR-049)。
        peer: { handle: 'bob', displayName: 'Bob', revision: 2 },
        message: {
          seq: 3,
          // 会話は、会話の識別子で示し、送信者が自分であるかを、own で運ぶ(ADR-048)。
          conversationId,
          own: false,
          // 送信の識別子は、メッセージの項目である(ADR-036)。
          sendId: 'send-1',
          body: 'hello',
          sentAt: '2026-11-21T03:04:05.123456Z',
          sentAtMicros: 1795230245123456,
        },
      },
    ])
  })

  it('形式に合わないイベントは、捨てる', () => {
    const { events, socket } = connect()

    socket.receive('not json')
    socket.receive(JSON.stringify(null))
    socket.receive(JSON.stringify({ type: 'unknown' }))
    socket.receive(JSON.stringify({ type: 'message', message: wireMessage }))
    socket.receive(JSON.stringify({ type: 'message', message: { ...wireMessage, seq: '3' }, peer: wirePeer }))
    // メッセージが、送信の識別子を持たない(ADR-036)。
    socket.receive(JSON.stringify({ type: 'message', message: { ...wireMessage, sendId: undefined }, peer: wirePeer }))
    socket.receive(JSON.stringify({ type: 'message', message: { ...wireMessage, sendId: 3 }, peer: wirePeer }))
    // 定期の知らせは、通知しない。
    socket.receive(JSON.stringify({ type: 'keepalive' }))
    // 相手のプロフィールがない、または、形式に合わない配信(送信の日時が、日時として読めないものを含む)。
    socket.receive(JSON.stringify({ type: 'message', message: wireMessage }))
    socket.receive(JSON.stringify({ type: 'message', message: wireMessage, peer: { handle: 'bob', displayName: 'Bob' } }))
    socket.receive(JSON.stringify({ type: 'message', message: wireMessage, peer: null }))
    // 以前の形式(参加者と、送信者)の配信。
    socket.receive(
      JSON.stringify({
        type: 'message',
        message: { participants: ['alice', 'bob'], seq: 3, sender: { handle: 'bob', displayName: 'Bob' }, sendId: 's', body: 'b', sentAt: wireMessage.sentAt },
        peer: wirePeer,
      }),
    )
    socket.receive(JSON.stringify({ type: 'message', message: { ...wireMessage, own: 'false' }, peer: wirePeer }))
    socket.receive(
      JSON.stringify({ type: 'message', message: { ...wireMessage, sentAt: 'not-a-date' }, peer: wirePeer }),
    )
    socket.receive(new ArrayBuffer(4))

    expect(events).toEqual([])
  })

  it('接続が切れたことを、1回だけ通知する', () => {
    const { events, socket } = connect()
    socket.receive(ready)

    socket.serverClose()
    socket.serverClose()

    expect(events).toEqual(['ready', 'closed'])
  })

  it('終了コード 4401 で閉じられた場合は、ログイン状態が無効になったこととして、通知する(RL-19)', () => {
    const { events, socket } = connect()
    socket.receive(ready)

    socket.serverClose(4401)

    expect(events).toEqual(['ready', 'session-ended'])
  })

  it('そのほかの終了コードは、ログイン状態が無効になったこととしては、通知しない', () => {
    for (const code of [1000, 1006, 1008, 4400, 4402]) {
      const { events, socket } = connect()
      socket.serverClose(code)
      expect(events).toEqual(['closed'])
    }
  })

  it('接続の確立に失敗した場合も、切れたことを通知する', () => {
    const { events, socket } = connect()

    // ブラウザは、確立に失敗した場合、error の後に、close を通知する。
    socket.dispatchEvent(new Event('error'))
    socket.serverClose()

    expect(events).toEqual(['closed'])
  })

  it('WebSocket を作れなかった場合も、切れたことを通知する', () => {
    FakeWebSocket.failOnConstruct = true
    const { events, listener } = recordingListener()

    const connection = new WebSocketRealtime().connect('alice', listener)

    expect(events).toEqual(['closed'])
    expect(() => connection.close()).not.toThrow()
  })

  it('close は、接続を閉じる。閉じた後は、通知しない(WS-41)', () => {
    const { events, connection, socket } = connect()
    socket.receive(ready)

    connection.close()
    socket.receive(JSON.stringify({ type: 'message', message: wireMessage }))
    socket.serverClose()

    expect(socket.closeCalls).toBe(1)
    expect(events).toEqual(['ready'])
  })

  describe('途絶えたことの判定(ADR-034、RC-02)', () => {
    beforeEach(() => {
      vi.useFakeTimers()
    })
    afterEach(() => {
      vi.useRealTimers()
    })

    it('受信を開始した後、どのメッセージも届かない時間が、25秒を超えると、切断を通知してから、接続を閉じる', () => {
      const { events, socket } = connect()
      socket.receive(ready)

      vi.advanceTimersByTime(SILENCE_LIMIT_MS - 1)
      expect(events).toEqual(['ready'])
      expect(socket.closeCalls).toBe(0)

      vi.advanceTimersByTime(1)
      expect(events).toEqual(['ready', 'closed'])
      expect(socket.closeCalls).toBe(1)

      // 以後、その接続からの通知は、行わない。
      socket.receive(JSON.stringify({ type: 'message', message: wireMessage, peer: wirePeer }))
      socket.serverClose()
      expect(events).toEqual(['ready', 'closed'])
    })

    it('25秒は、サーバーの間隔(10秒)の2倍より長く、30秒より短い(ADR-034)', () => {
      // サーバーの間隔は、server/internal/adapter/wsaccept の KeepaliveInterval(10秒)である。
      // 一方を変えると、このテストが失敗する。値を変える変更は、他方と、通信の形式の説明を、併せて直す。
      expect(SILENCE_LIMIT_MS).toBe(25_000)
      expect(SILENCE_LIMIT_MS).toBeGreaterThan(2 * 10_000)
      expect(SILENCE_LIMIT_MS).toBeLessThan(30_000)
    })

    it('定期の知らせと、配信と、形式に合わないメッセージは、時間を数え直す', () => {
      const { events, socket } = connect()
      socket.receive(ready)

      for (const data of [
        JSON.stringify({ type: 'keepalive' }),
        JSON.stringify({ type: 'message', message: wireMessage, peer: wirePeer }),
        'not json',
        JSON.stringify({ type: 'unknown' }),
      ]) {
        vi.advanceTimersByTime(SILENCE_LIMIT_MS - 1)
        socket.receive(data)
      }
      vi.advanceTimersByTime(SILENCE_LIMIT_MS - 1)
      expect(events).not.toContain('closed')
      expect(socket.closeCalls).toBe(0)

      vi.advanceTimersByTime(1)
      expect(events.at(-1)).toBe('closed')
    })

    it('受信を開始する前は、判定しない', () => {
      const { events, socket } = connect()

      vi.advanceTimersByTime(SILENCE_LIMIT_MS * 3)

      expect(events).toEqual([])
      expect(socket.closeCalls).toBe(0)
    })

    it('application が閉じた場合と、接続が閉じられた場合は、数えるのをやめる', () => {
      const closedByApp = connect()
      closedByApp.socket.receive(ready)
      closedByApp.connection.close()
      const closedByServer = connect()
      closedByServer.socket.receive(ready)
      closedByServer.socket.serverClose()

      vi.advanceTimersByTime(SILENCE_LIMIT_MS * 2)

      expect(closedByApp.events).toEqual(['ready'])
      expect(closedByApp.socket.closeCalls).toBe(1)
      expect(closedByServer.events).toEqual(['ready', 'closed'])
      expect(vi.getTimerCount()).toBe(0)
    })
  })

  it('端末からは、何も送らない', () => {
    const { socket } = connect()
    socket.receive(ready)
    socket.receive(JSON.stringify({ type: 'message', message: wireMessage }))

    expect(socket.sent).toEqual([])
  })
})
