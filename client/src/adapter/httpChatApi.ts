import type {
  ChatApi,
  ConversationListResult,
  FindPeerResult,
  HistoryResult,
  NewerResult,
  SendRequest,
  SendResult,
} from '../application/port/chatApi'
import type { components } from './generated/openapi'
import {
  isRecord,
  isWireConversationSummary,
  isWireMessage,
  isWireUserProfile,
  sessionIdHeader,
  toConversationEntry,
  toMessage,
  toRejection,
  toUserProfile,
} from './wire'

type SendMessageRequest = components['schemas']['SendMessageRequest']

function messagesUrl(peer: string): string {
  return `/api/direct-conversations/${encodeURIComponent(peer)}/messages`
}

/**
 * サーバーへの、認証を要する操作を、HTTP で行う(ADR-002)。
 *
 * ログイン状態の識別子を、要求ヘッダーで添える。ログイン状態を示す資格は、ブラウザが、Cookie として保ち、
 * 同じオリジンの要求に付ける。このコードは、資格に触れない(ADR-014)。
 *
 * 結果は、3つに分けて返す。
 * - 完了: 200 で、定めた形式の応答を得た。
 * - 拒否: 4xx で、ErrorResponse を得た(認証の拒否を含む)。
 * - 完了できなかった: 要求が失敗した。5xx を得た。応答が、形式に合わない。
 */
export class HttpChatApi implements ChatApi {
  /** 入力は、検証せず、整えずに送る。検証は、サーバーが行う。 */
  async findPeer(sessionId: string, handle: string): Promise<FindPeerResult> {
    try {
      const response = await fetch(`/api/users/${encodeURIComponent(handle)}`, {
        headers: { [sessionIdHeader]: sessionId },
      })
      if (response.status === 200) {
        const body: unknown = await response.json()
        return isWireUserProfile(body) ? { kind: 'found', peer: toUserProfile(body) } : { kind: 'failed' }
      }
      const rejection = await toRejection(response)
      return rejection ? { kind: 'rejected', code: rejection.code } : { kind: 'failed' }
    } catch {
      return { kind: 'failed' }
    }
  }

  /** 会話の一覧を、1回分取得する(ADR-029)。位置は、解釈せずに、そのまま添える。 */
  async listConversations(sessionId: string, cursor: string | null): Promise<ConversationListResult> {
    const query = cursor === null ? '' : `?cursor=${encodeURIComponent(cursor)}`
    try {
      const response = await fetch(`/api/direct-conversations${query}`, {
        headers: { [sessionIdHeader]: sessionId },
      })
      if (response.status === 200) {
        const body: unknown = await response.json()
        if (!isRecord(body) || !Array.isArray(body.conversations) || !body.conversations.every(isWireConversationSummary)) {
          return { kind: 'failed' }
        }
        const { nextCursor } = body
        if (nextCursor !== undefined && (typeof nextCursor !== 'string' || nextCursor === '')) {
          return { kind: 'failed' }
        }
        return {
          kind: 'loaded',
          entries: body.conversations.map(toConversationEntry),
          nextCursor: nextCursor ?? null,
        }
      }
      const rejection = await toRejection(response)
      return rejection ? { kind: 'rejected', code: rejection.code } : { kind: 'failed' }
    } catch {
      return { kind: 'failed' }
    }
  }

  /** 履歴を、1回分取得する(ADR-029)。before は、この連番より前から読む指定である。 */
  async listMessages(sessionId: string, peer: string, before: number | null): Promise<HistoryResult> {
    const query = before === null ? '' : `?before=${String(before)}`
    try {
      const response = await fetch(`${messagesUrl(peer)}${query}`, {
        headers: { [sessionIdHeader]: sessionId },
      })
      if (response.status === 200) {
        const body: unknown = await response.json()
        if (
          !isRecord(body) ||
          !Array.isArray(body.messages) ||
          !body.messages.every(isWireMessage) ||
          typeof body.hasOlder !== 'boolean'
        ) {
          return { kind: 'failed' }
        }
        return { kind: 'loaded', messages: body.messages.map(toMessage), hasOlder: body.hasOlder }
      }
      const rejection = await toRejection(response)
      return rejection ? { kind: 'rejected', code: rejection.code } : { kind: 'failed' }
    } catch {
      return { kind: 'failed' }
    }
  }

  /**
   * 履歴の、after より後のメッセージを、古い方から1回分取得する(切断からの復帰。RC-08)。
   * 応答の hasNewer が、真偽でなければ、形式に合わない応答として扱う。
   */
  async listMessagesAfter(sessionId: string, peer: string, after: number): Promise<NewerResult> {
    try {
      const response = await fetch(`${messagesUrl(peer)}?after=${String(after)}`, {
        headers: { [sessionIdHeader]: sessionId },
      })
      if (response.status === 200) {
        const body: unknown = await response.json()
        if (
          !isRecord(body) ||
          !Array.isArray(body.messages) ||
          !body.messages.every(isWireMessage) ||
          typeof body.hasNewer !== 'boolean'
        ) {
          return { kind: 'failed' }
        }
        return { kind: 'loaded', messages: body.messages.map(toMessage), hasNewer: body.hasNewer }
      }
      const rejection = await toRejection(response)
      return rejection ? { kind: 'rejected', code: rejection.code } : { kind: 'failed' }
    } catch {
      return { kind: 'failed' }
    }
  }

  /** 本文は、検証せず、整えずに送る。検証は、サーバーが行う。 */
  async sendMessage(request: SendRequest): Promise<SendResult> {
    const payload: SendMessageRequest = { sendId: request.sendId, body: request.body }
    try {
      const response = await fetch(messagesUrl(request.peer), {
        method: 'POST',
        headers: {
          'Content-Type': 'application/json',
          [sessionIdHeader]: request.sessionId,
        },
        body: JSON.stringify(payload),
      })

      if (response.status === 200) {
        const body: unknown = await response.json()
        if (!isRecord(body) || !isWireMessage(body.message)) {
          return { kind: 'failed' }
        }
        return { kind: 'completed', message: toMessage(body.message) }
      }
      const rejection = await toRejection(response)
      return rejection ? { kind: 'rejected', code: rejection.code } : { kind: 'failed' }
    } catch {
      return { kind: 'failed' }
    }
  }
}
