import type { ConversationEntry, Message, Profile, RejectionCode, UserProfile } from '../model'

/**
 * 会話の指定(ADR-048、C-40)。成立した会話は、会話の識別子で、成立していない会話は、相手の識別名で指定する。
 */
export type ConversationTarget = { kind: 'conversation'; conversationId: string } | { kind: 'peer'; handle: string }

/**
 * 取得の応答が運ぶ、成立した会話の、会話の識別子と、相手のプロフィール。成立していない会話(識別名による指定)の
 * 応答では、null である。
 */
export type ResolvedConversation = { conversationId: string; peer: Profile } | null

/** 履歴の取得の結果。 */
export type HistoryResult =
  /** messages は、連番の順。hasOlder は、返したものより古いメッセージがあるか。 */
  | { kind: 'loaded'; messages: Message[]; hasOlder: boolean; conversation: ResolvedConversation }
  /** サーバーが拒否した(認証の拒否を含む)。 */
  | { kind: 'rejected'; code: RejectionCode }
  /** 取得できなかった(要求が失敗した、サーバーが完了できなかった、応答が形式に合わない)。 */
  | { kind: 'failed' }

/** 位置より後のメッセージの取得(切断からの復帰。C-30)の結果。 */
export type NewerResult =
  /** messages は、連番の順。hasNewer は、返したものより新しいメッセージがあるか。 */
  | { kind: 'loaded'; messages: Message[]; hasNewer: boolean; conversation: ResolvedConversation }
  | { kind: 'rejected'; code: RejectionCode }
  | { kind: 'failed' }

/** 会話の一覧の取得の結果。 */
export type ConversationListResult =
  /**
   * entries は、最後のメッセージの日時が新しい順。peer は、その会話の相手のプロフィールである。
   * nextCursor は、続きを始める位置(解釈しない値)。続きがなければ、null。
   */
  | { kind: 'loaded'; entries: { entry: ConversationEntry; peer: Profile }[]; nextCursor: string | null }
  | { kind: 'rejected'; code: RejectionCode }
  | { kind: 'failed' }

/** 送信の結果。 */
export type SendResult =
  /** 完了した。 */
  | { kind: 'completed'; message: Message }
  /** サーバーが拒否した(認証の拒否を含む)。 */
  | { kind: 'rejected'; code: RejectionCode }
  /** 送信できなかった(要求が失敗した、サーバーが完了できなかった、応答が形式に合わない)。 */
  | { kind: 'failed' }

/** 相手の特定の結果。 */
export type FindPeerResult =
  /** conversation は、自分と、成立した会話がある場合の、会話の識別子と、相手のプロフィールの番号である。 */
  | { kind: 'found'; peer: UserProfile; conversation: { conversationId: string; revision: number } | null }
  | { kind: 'rejected'; code: RejectionCode }
  | { kind: 'failed' }

export type SendRequest = {
  /** ログイン状態の識別子 */
  sessionId: string
  /** 会話の指定(C-40) */
  target: ConversationTarget
  sendId: string
  body: string
}

/**
 * サーバーへの操作(相手の特定、会話の一覧の取得、履歴の取得、送信)。認証を要する。
 * ログイン状態の識別子を、受け取って添える。資格は、ブラウザが付ける(ADR-014)。
 */
export interface ChatApi {
  findPeer(sessionId: string, handle: string): Promise<FindPeerResult>
  /**
   * 会話の一覧を、1回分取得する(ADR-029)。cursor は、前の結果の nextCursor。null は、先頭から。
   */
  listConversations(sessionId: string, cursor: string | null): Promise<ConversationListResult>
  /**
   * 履歴を、1回分取得する(ADR-029)。before は、この連番より前から読む指定。null は、最新のメッセージから。
   */
  listMessages(sessionId: string, target: ConversationTarget, before: number | null): Promise<HistoryResult>
  /**
   * 履歴の、after より後のメッセージを、古い方から、1回分取得する(切断からの復帰。C-30)。
   * listMessages と、操作を分けるのは、結果が示すものが、異なるためである(より古いものがあるか、より新しいものがあるか)。
   * after は、連番である。0 は、最初のメッセージからを表す。
   */
  listMessagesAfter(sessionId: string, target: ConversationTarget, after: number): Promise<NewerResult>
  sendMessage(request: SendRequest): Promise<SendResult>
}
