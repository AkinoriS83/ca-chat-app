import type { Message, Presence, Profile } from '../model'

/** 配信されたメッセージ。一覧の変化を兼ねる(ADR-032)。 */
export type DeliveredMessage = {
  /** メッセージ。送信の識別子と、会話の識別子は、メッセージが持つ(ADR-036、ADR-048)。 */
  message: Message
  /** 届ける相手(自分)から見た、会話の相手の、番号を持つプロフィール(ADR-049)。 */
  peer: Profile
}

/** 会話の相手の、プレゼンス(ADR-040)。相手は、会話の識別子で示す(ADR-048)。 */
export type ConversationPresence = {
  conversationId: string
  presence: Presence
}

/**
 * プロフィールの変更(ADR-049)。conversationId が null のものは、本人のプロフィールである。
 * そのほかは、その会話の相手のプロフィールである。
 */
export type ProfileChange = {
  conversationId: string | null
  profile: Profile
}

/** 接続からの通知を受ける。 */
export type RealtimeListener = {
  /**
   * 受信を開始できた(サーバーが、この接続を、配信の宛先として登録した)。self は、登録の後に読んだ、本人の
   * プロフィールである(ADR-049)。presences は、その時点の、会話を共有する相手の、プレゼンスの一覧である(ADR-040)。
   */
  onReady(self: Profile, presences: ConversationPresence[]): void
  onMessage(delivered: DeliveredMessage): void
  /** 相手の、プレゼンスの配信(ADR-040)。 */
  onPresence(presence: ConversationPresence): void
  /** プロフィールの変更の配信(ADR-049)。 */
  onProfile(change: ProfileChange): void
  /**
   * 接続の確立に失敗した、または、接続が切れた。受信を開始した後、どのメッセージも届かない時間が続き、
   * 接続が途絶えたと判定した場合も、含む(ADR-034。判定すると、通知してから、接続を閉じる)。
   * sessionEnded は、サーバーが、ログイン状態が無効になったことを示して、閉じたかを表す(ADR-014)。
   */
  onClosed(sessionEnded: boolean): void
}

export interface RealtimeConnection {
  /** 接続を閉じる。閉じた後は、通知しない。 */
  close(): void
}

/** リアルタイムの接続。 */
export interface RealtimeChannel {
  /** sessionId は、ログイン状態の識別子である。資格は、ブラウザが付ける。 */
  connect(sessionId: string, listener: RealtimeListener): RealtimeConnection
}
