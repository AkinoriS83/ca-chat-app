import type {
  RealtimeChannel,
  RealtimeConnection,
  RealtimeListener,
} from '../application/port/realtimeChannel'
import type { components } from './generated/openapi'
import {
  isRecord,
  isWireMessage,
  isWirePresence,
  isWireProfile,
  isWireProfileEvent,
  toConversationPresence,
  toMessage,
  toProfile,
  toProfileChange,
} from './wire'

type ReadyEvent = components['schemas']['ReadyEvent']
type MessageEvent = components['schemas']['MessageEvent']
type KeepaliveEvent = components['schemas']['KeepaliveEvent']
type PresenceEvent = components['schemas']['PresenceEvent']
type ProfileEvent = components['schemas']['ProfileEvent']

// 接続先のパス、ログイン状態の識別子を添えるクエリの名前、ログイン状態が無効になったことを示す終了コード。
// サーバー(wsaccept)と、同じ値を持つ(ADR-014)。
const realtimePath = '/api/realtime'
const sessionQuery = 'session'
const sessionEndedCode = 4401

/**
 * 受信を開始した後、どのメッセージも届かない時間が、これを超えると、接続が途絶えたと判定する(ADR-034)。
 * サーバー(wsaccept の KeepaliveInterval。10秒)と、組になる値である。ソースコードを共有しないため(ADR-001)、
 * 2つの値は、通信の形式の説明に並べて書き、併せて変える(ADR-034 の Consequences)。間隔の2倍より長く、30秒(RC-02)より短くする。
 */
export const SILENCE_LIMIT_MS = 25_000

const readyType: ReadyEvent['type'] = 'ready'
const messageType: MessageEvent['type'] = 'message'
const keepaliveType: KeepaliveEvent['type'] = 'keepalive'
const presenceType: PresenceEvent['type'] = 'presence'
const profileType: ProfileEvent['type'] = 'profile'

/**
 * 接続先を、表示中のページのオリジンから作る。
 * アドレスに載せるのは、ログイン状態の識別子だけである。資格は、ブラウザが、Cookie で付ける。
 */
function realtimeUrl(sessionId: string): string {
  const scheme = location.protocol === 'https:' ? 'wss:' : 'ws:'
  return `${scheme}//${location.host}${realtimePath}?${sessionQuery}=${encodeURIComponent(sessionId)}`
}

/**
 * リアルタイムの接続を、ブラウザの WebSocket で行う(ADR-002)。
 * 端末からは、何も送らない。再接続は、行わない(application が行う)。
 *
 * 知らせのプレゼンスの一覧のうち、形式に合わない要素は除き(一覧が配列でなければ、空として)、受信の開始は、
 * 通知する。形式に合わない、プレゼンスの配信は、捨てる(受信は、開始できており、
 * 除いた相手は、保持していない相手として、どちらとも示されない。PS-10)。形式に合わない、プロフィールの変更の配信と、
 * メッセージの配信も、捨てる。知らせが、本人のプロフィール(self)を、形式に合う形で持たなければ、知らせを捨てる
 * (受信を開始したとは、通知しない。application が、10秒の上限で、確立できなかった場合と同じに扱う。C-29)。ping と pong には、関わらない(ブラウザが返す。ADR-038)。
 *
 * 受信を開始した後は、テキストのメッセージ(定期の知らせ、配信。形式に合わないものを含む)を受けるたびに、
 * 時間を数え直し、SILENCE_LIMIT_MS を超えると、途絶えたと判定する(ADR-034)。判定すると、切断を通知してから、
 * 接続を閉じる。受信を開始する前は、数えない(10秒の上限は、application が数える。C-29)。
 * タイマーは、ブラウザのものを、直接使う。adapter は、ブラウザのAPIを、直接使う層であり、ポート Timer は、
 * application のためのものである。テストは、Vitest の、時間を進める手段で、タイマーを置き換える。
 */
export class WebSocketRealtime implements RealtimeChannel {
  connect(sessionId: string, listener: RealtimeListener): RealtimeConnection {
    let finished = false
    let silence: ReturnType<typeof setTimeout> | undefined
    const stopSilence = (): void => {
      if (silence !== undefined) {
        clearTimeout(silence)
        silence = undefined
      }
    }
    const finish = (notify: boolean, sessionEnded = false): void => {
      if (finished) {
        return
      }
      finished = true
      stopSilence()
      if (notify) {
        listener.onClosed(sessionEnded)
      }
    }

    let socket: WebSocket
    try {
      socket = new WebSocket(realtimeUrl(sessionId))
    } catch {
      finish(true)
      return { close: () => undefined }
    }

    const restartSilence = (): void => {
      stopSilence()
      silence = setTimeout(() => {
        // 途絶えた。閉じたことの通知を待たずに、切断を通知してから、閉じる(ADR-034)。
        finish(true)
        socket.close()
      }, SILENCE_LIMIT_MS)
    }

    socket.addEventListener('message', (event) => {
      if (finished) {
        return
      }
      if (silence !== undefined && typeof event.data === 'string') {
        restartSilence()
      }
      const data = parse(event.data)
      if (!isRecord(data)) {
        return
      }
      if (data.type === readyType) {
        if (!isWireProfile(data.self)) {
          return
        }
        if (silence === undefined) {
          restartSilence()
        }
        const presences = Array.isArray(data.presences) ? data.presences.filter(isWirePresence) : []
        listener.onReady(toProfile(data.self), presences.map(toConversationPresence))
        return
      }
      if (data.type === keepaliveType) {
        // 定期の知らせは、時間を数え直すだけで、通知しない。
        return
      }
      if (data.type === presenceType) {
        if (isWirePresence(data.presence)) {
          listener.onPresence(toConversationPresence(data.presence))
        }
        return
      }
      if (data.type === profileType) {
        if (isWireProfileEvent(data)) {
          listener.onProfile(toProfileChange(data))
        }
        return
      }
      // 相手のプロフィール(peer)が、番号を持つプロフィールでなければ、その配信を捨てる。
      if (data.type === messageType && isWireMessage(data.message) && isWireProfile(data.peer)) {
        listener.onMessage({ message: toMessage(data.message), peer: toProfile(data.peer) })
      }
    })
    // 接続の確立に失敗した場合も、ブラウザは、close を通知する。
    // サーバーが、ログイン状態が無効になったことを示して閉じた場合を、終了コードで見分ける。
    socket.addEventListener('close', (event) => finish(true, event.code === sessionEndedCode))

    return {
      close: () => {
        // 閉じた後は、通知しない。
        finish(false)
        socket.close()
      },
    }
  }
}

function parse(data: unknown): unknown {
  if (typeof data !== 'string') {
    return undefined
  }
  try {
    return JSON.parse(data) as unknown
  } catch {
    return undefined
  }
}
