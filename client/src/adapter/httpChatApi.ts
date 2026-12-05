import type {
  ChatApi,
  ConversationListResult,
  ConversationTarget,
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
  isWireFoundUser,
  isWireMessage,
  isWireResolvedConversation,
  sessionIdHeader,
  toConversationEntry,
  toFoundPeer,
  toMessage,
  toRejection,
  toResolvedConversation,
} from './wire'

type SendMessageRequest = components['schemas']['SendMessageRequest']

/**
 * 会話の指定から、メッセージの操作のパスを選ぶ(ADR-048、DD-15)。成立した会話は、会話の識別子で、成立していない
 * 会話は、相手の識別名で指定する。どちらの値も、検証せず、encodeURIComponent で埋める(パスの区切りを含めない)。
 */
function messagesUrl(target: ConversationTarget): string {
  return target.kind === 'conversation'
    ? `/api/conversations/${encodeURIComponent(target.conversationId)}/messages`
    : `/api/direct-conversations/${encodeURIComponent(target.handle)}/messages`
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
        return isWireFoundUser(body) ? { kind: 'found', ...toFoundPeer(body) } : { kind: 'failed' }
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

  /**
   * 履歴を、1回分取得する(ADR-029)。before は、この連番より前から読む指定である。
   * 応答の会話の識別子と相手は、ともに持つか、ともに持たない。一方だけの応答は、形式に合わない応答として扱う。
   */
  async listMessages(sessionId: string, target: ConversationTarget, before: number | null): Promise<HistoryResult> {
    const query = before === null ? '' : `?before=${String(before)}`
    try {
      const response = await fetch(`${messagesUrl(target)}${query}`, {
        headers: { [sessionIdHeader]: sessionId },
      })
      if (response.status === 200) {
        const body: unknown = await response.json()
        if (
          !isRecord(body) ||
          !Array.isArray(body.messages) ||
          !body.messages.every(isWireMessage) ||
          typeof body.hasOlder !== 'boolean' ||
          !isWireResolvedConversation(body)
        ) {
          return { kind: 'failed' }
        }
        return {
          kind: 'loaded',
          messages: body.messages.map(toMessage),
          hasOlder: body.hasOlder,
          conversation: toResolvedConversation(body),
        }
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
  async listMessagesAfter(sessionId: string, target: ConversationTarget, after: number): Promise<NewerResult> {
    try {
      const response = await fetch(`${messagesUrl(target)}?after=${String(after)}`, {
        headers: { [sessionIdHeader]: sessionId },
      })
      if (response.status === 200) {
        const body: unknown = await response.json()
        if (
          !isRecord(body) ||
          !Array.isArray(body.messages) ||
          !body.messages.every(isWireMessage) ||
          typeof body.hasNewer !== 'boolean' ||
          !isWireResolvedConversation(body)
        ) {
          return { kind: 'failed' }
        }
        return {
          kind: 'loaded',
          messages: body.messages.map(toMessage),
          hasNewer: body.hasNewer,
          conversation: toResolvedConversation(body),
        }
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
      const response = await fetch(messagesUrl(request.target), {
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
