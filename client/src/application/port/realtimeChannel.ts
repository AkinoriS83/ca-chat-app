import type { Message, Presence, UserProfile } from '../model'

/** 配信されたメッセージ。一覧の変化を兼ねる(ADR-032)。 */
export type DeliveredMessage = {
  /** 会話の参加者2人の、識別名と表示名。識別名の昇順。 */
  participants: UserProfile[]
  /** メッセージ。送信の識別子は、メッセージが持つ(ADR-036)。 */
  message: Message
}

/** 相手の、識別名と、プレゼンス(ADR-040)。 */
export type PeerPresence = {
  handle: string
  presence: Presence
}

/** 接続からの通知を受ける。 */
export type RealtimeListener = {
  /**
   * 受信を開始できた(サーバーが、この接続を、配信の宛先として登録した)。presences は、その時点の、
   * 会話を共有する相手の、プレゼンスの一覧である(ADR-040)。
   */
  onReady(presences: PeerPresence[]): void
  onMessage(delivered: DeliveredMessage): void
  /** 相手の、プレゼンスの配信(ADR-040)。 */
  onPresence(presence: PeerPresence): void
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
