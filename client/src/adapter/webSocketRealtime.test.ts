// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import type { PeerPresence, RealtimeListener } from '../application/port/realtimeChannel'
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
  const readies: PeerPresence[][] = []
  const listener: RealtimeListener = {
    onReady: (presences) => {
      readies.push(presences)
      events.push('ready')
    },
    onMessage: (delivered) => events.push(delivered),
    onPresence: (presence) => events.push({ presence }),
    onClosed: (sessionEnded) => events.push(sessionEnded ? 'session-ended' : 'closed'),
  }
  return { events, readies, listener }
}

const wireMessage = {
  participants: ['alice', 'bob'],
  seq: 3,
  sender: { handle: 'bob', displayName: 'Bob' },
  sendId: 'send-1',
  body: 'hello',
  sentAt: '2026-11-21T03:04:05.123456Z',
}

const profiles = [
  { handle: 'alice', displayName: 'Alice', extra: 'ignored' },
  { handle: 'bob', displayName: 'Bob' },
]

describe('WebSocketRealtime', () => {
  beforeEach(() => {
    FakeWebSocket.instances = []
    FakeWebSocket.failOnConstruct = false
    vi.stubGlobal('WebSocket', FakeWebSocket)
  })

  function connect(sessionId = 'session-1') {
    const { events, readies, listener } = recordingListener()
    const connection = new WebSocketRealtime().connect(sessionId, listener)
    const socket = FakeWebSocket.instances.at(-1)
    if (!socket) {
      throw new Error('WebSocket が、作られていない')
    }
    return { events, readies, connection, socket }
  }

  // ADR-040、PS-10: 知らせの、プレゼンスの一覧と、プレゼンスの配信。
  describe('プレゼンス', () => {
    it('知らせのプレゼンスの一覧を、受信の開始の通知に渡す。識別名と、プレゼンスだけを写す', () => {
      const { readies, socket } = connect()

      socket.receive(
        JSON.stringify({
          type: 'ready',
          presences: [
            { handle: 'Bob', online: true, extra: 'ignored' },
            { handle: 'carol', online: false },
          ],
        }),
      )

      expect(readies).toEqual([
        [
          { handle: 'Bob', presence: 'online' },
          { handle: 'carol', presence: 'offline' },
        ],
      ])
    })

    it('一覧の、形式に合わない要素は除き、受信の開始は、通知する', () => {
      const { events, readies, socket } = connect()

      socket.receive(
        JSON.stringify({
          type: 'ready',
          presences: [{ handle: 'bob', online: 'yes' }, { online: true }, null, 'carol', { handle: 'dave', online: true }],
        }),
      )

      expect(events).toEqual(['ready'])
      expect(readies).toEqual([[{ handle: 'dave', presence: 'online' }]])
    })

    it('一覧が、配列でなければ、空として、受信の開始を通知する', () => {
      for (const presences of [undefined, null, { handle: 'bob', online: true }, 'bob']) {
        const { readies, socket } = connect()

        socket.receive(JSON.stringify({ type: 'ready', presences }))

        expect(readies).toEqual([[]])
      }
    })

    it('プレゼンスの配信を、通知する。形式に合わないものは、捨てる', () => {
      const { events, socket } = connect()
      socket.receive(JSON.stringify({ type: 'ready', presences: [] }))

      socket.receive(JSON.stringify({ type: 'presence', presence: { handle: 'bob', online: false } }))
      socket.receive(JSON.stringify({ type: 'presence', presence: { handle: 'bob' } }))
      socket.receive(JSON.stringify({ type: 'presence', presence: { handle: 1, online: true } }))
      socket.receive(JSON.stringify({ type: 'presence' }))
      socket.receive(JSON.stringify({ type: 'presence', presence: { handle: 'carol', online: true } }))

      expect(events).toEqual([
        'ready',
        { presence: { handle: 'bob', presence: 'offline' } },
        { presence: { handle: 'carol', presence: 'online' } },
      ])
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

  it('ready と、メッセージの配信を、通知する', () => {
    const { events, socket } = connect()

    socket.receive(JSON.stringify({ type: 'ready' }))
    socket.receive(JSON.stringify({ type: 'message', message: wireMessage, participantProfiles: profiles }))

    expect(events).toEqual([
      'ready',
      {
        // 参加者は、識別名と表示名の組で運ぶ(ADR-032)。
        participants: [
          { handle: 'alice', displayName: 'Alice' },
          { handle: 'bob', displayName: 'Bob' },
        ],
        message: {
          seq: 3,
          sender: { handle: 'bob', displayName: 'Bob' },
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
    socket.receive(JSON.stringify({ type: 'message', message: { ...wireMessage, seq: '3' }, participantProfiles: profiles }))
    // メッセージが、送信の識別子を持たない(ADR-036)。
    socket.receive(JSON.stringify({ type: 'message', message: { ...wireMessage, sendId: undefined }, participantProfiles: profiles }))
    socket.receive(JSON.stringify({ type: 'message', message: { ...wireMessage, sendId: 3 }, participantProfiles: profiles }))
    // 定期の知らせは、通知しない。
    socket.receive(JSON.stringify({ type: 'keepalive' }))
    // 参加者の識別名と表示名がない、または、形式に合わない配信(送信の日時が、日時として読めないものを含む)。
    socket.receive(JSON.stringify({ type: 'message', message: wireMessage }))
    socket.receive(JSON.stringify({ type: 'message', message: wireMessage, participantProfiles: ['alice', 'bob'] }))
    socket.receive(JSON.stringify({ type: 'message', message: wireMessage, participantProfiles: null }))
    socket.receive(
      JSON.stringify({ type: 'message', message: { ...wireMessage, sentAt: 'not-a-date' }, participantProfiles: profiles }),
    )
    socket.receive(new ArrayBuffer(4))

    expect(events).toEqual([])
  })

  it('接続が切れたことを、1回だけ通知する', () => {
    const { events, socket } = connect()
    socket.receive(JSON.stringify({ type: 'ready' }))

    socket.serverClose()
    socket.serverClose()

    expect(events).toEqual(['ready', 'closed'])
  })

  it('終了コード 4401 で閉じられた場合は、ログイン状態が無効になったこととして、通知する(RL-19)', () => {
    const { events, socket } = connect()
    socket.receive(JSON.stringify({ type: 'ready' }))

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
    socket.receive(JSON.stringify({ type: 'ready' }))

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
      socket.receive(JSON.stringify({ type: 'ready' }))

      vi.advanceTimersByTime(SILENCE_LIMIT_MS - 1)
      expect(events).toEqual(['ready'])
      expect(socket.closeCalls).toBe(0)

      vi.advanceTimersByTime(1)
      expect(events).toEqual(['ready', 'closed'])
      expect(socket.closeCalls).toBe(1)

      // 以後、その接続からの通知は、行わない。
      socket.receive(JSON.stringify({ type: 'message', message: wireMessage, participantProfiles: profiles }))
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
      socket.receive(JSON.stringify({ type: 'ready' }))

      for (const data of [
        JSON.stringify({ type: 'keepalive' }),
        JSON.stringify({ type: 'message', message: wireMessage, participantProfiles: profiles }),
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
      closedByApp.socket.receive(JSON.stringify({ type: 'ready' }))
      closedByApp.connection.close()
      const closedByServer = connect()
      closedByServer.socket.receive(JSON.stringify({ type: 'ready' }))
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
    socket.receive(JSON.stringify({ type: 'ready' }))
    socket.receive(JSON.stringify({ type: 'message', message: wireMessage }))

    expect(socket.sent).toEqual([])
  })
})
