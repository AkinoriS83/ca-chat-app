// application の型。ui と、ポート(adapter が実装する)が参照する。

/**
 * 対応する言語(日本語と英語)。端末の表示言語は、このどちらかである。
 * 値は、ブラウザに保つ値と、同じである(ADR-026)。決める規則は、displayLanguage.ts にある。
 */
export type DisplayLanguage = 'ja' | 'en'

/** 利用者。他の利用者に見せるのは、識別名と表示名だけである(RL-27)。 */
export type UserProfile = {
  /** 識別名。登録した通りの、大文字と小文字で持つ。 */
  handle: string
  /** 表示名 */
  displayName: string
}

/** 完了したメッセージ。 */
export type Message = {
  /** 会話ごとの連番。表示の並びは、この順とする(ADR-010)。 */
  seq: number
  sender: { handle: string; displayName: string }
  /**
   * 送信の識別子(ADR-036)。送信者が誰であっても持つ。保っている送信との対応付けは、送信者と、この値の、
   * 文字列の一致で判定する(C-6)。
   */
  sendId: string
  body: string
  /** 送信の日時(サーバーが保管した日時。UTC の文字列)。 */
  sentAt: string
  /** 送信の日時を、協定世界時の起点からのマイクロ秒で表した値。保管先の精度のまま、比べるために持つ(ADR-032)。 */
  sentAtMicros: number
}

/** 会話の一覧の1件。会話は、相手の識別名で見分ける(ADR-030)。 */
export type ConversationEntry = {
  peer: UserProfile
  /** 最後のメッセージの連番。届いた情報のうち、連番が大きい方を採る(ADR-032)。 */
  lastMessageSeq: number
  /** 最後のメッセージの、送信の日時(UTC の文字列)。 */
  lastMessageAt: string
  /** lastMessageAt を、協定世界時の起点からのマイクロ秒で表した値。並べ替えに使う。 */
  lastMessageAtMicros: number
}

/**
 * 相手のプレゼンス(ADR-040)。真偽で持たないのは、保持していないこと(undefined)を、オフラインと
 * 取り違えないためである(DD-21、PS-10)。
 */
export type Presence = 'online' | 'offline'

/** 取得の続き(一覧の続き、より古いメッセージ)の状態。unknown は、最初の1回分を、取得し終えていないことを表す。 */
export type MoreState = 'unknown' | 'available' | 'loading' | 'failed' | 'none'

/** 会話の一覧の状態。 */
export type ConversationListState = {
  /** 先頭の1回分の取得。loaded になるまでは、「会話がない」と示さない。 */
  status: 'loading' | 'loaded' | 'failed'
  /** 最後のメッセージの日時が、新しい順。 */
  entries: ConversationEntry[]
  /** 一覧の続き。 */
  more: MoreState
}

/** 送信中のメッセージと、送信できなかったメッセージ。送信の識別子をキーとして保持する(ADR-011)。 */
export type Outgoing = {
  sendId: string
  body: string
  status: 'sending' | 'failed'
}

/** サーバーが操作を拒否した理由。 */
export type RejectionCode =
  | 'invalid_body'
  | 'invalid_input'
  | 'invalid_peer'
  | 'not_found'
  | 'unauthenticated'
  | 'invalid_fields'
  | 'handle_taken'
  | 'invalid_signup_credential'
  | 'login_failed'
  | 'rate_limited'
  | 'other'

/** 入力の項目。拒否が、正しくない項目を挙げるために使う。 */
export type InputField = 'contact' | 'handle' | 'displayName' | 'secret'

/** 登録とログインの操作が、完了しなかった理由。'failed' は、完了できなかったこと(拒否ではない)を表す。 */
export type FormError = {
  code: RejectionCode | 'failed'
  /** 正しくない項目のすべて。code が invalid_fields の場合だけ。 */
  fields: InputField[]
}

/** ログインしていないときに示す画面。 */
export type SignedOutScreen = 'login' | 'signupRequest' | 'signupComplete'

/** ログインしていないときに示す知らせ。 */
export type SignedOutNotice = 'sessionEnded' | 'signupRequested' | 'signupCompleted'

/** ログイン状態。 */
export type SessionState =
  /** ログイン状態を、確かめている。 */
  | { kind: 'checking' }
  /** 確かめられなかった。ログインしていないとは、示さない。やり直せる(RL-23)。 */
  | { kind: 'unknown' }
  | {
      kind: 'signedOut'
      screen: SignedOutScreen
      /** 操作の結果を、待っている。 */
      pending: boolean
      error: FormError | null
      notice: SignedOutNotice | null
    }
  | { kind: 'signedIn'; user: UserProfile; logout: 'idle' | 'pending' | 'failed' }

/** 相手の特定の状態。 */
export type PeerSearch = {
  pending: boolean
  /** 特定した相手。 */
  found: UserProfile | null
  error: RejectionCode | 'failed' | null
}

/** 開いている会話の状態。 */
export type Conversation = {
  peer: UserProfile
  history: 'loading' | 'loaded' | 'failed'
  /** 履歴の取得が拒否された理由。拒否でなく、取得できなかった場合は、null。 */
  historyRejection: RejectionCode | null
  /** 完了したメッセージ。連番の順。 */
  messages: Message[]
  /** 送信中と、送信できなかったメッセージ。送信した順。 */
  outgoing: Outgoing[]
  /** 入力欄の内容。 */
  draft: string
  /** 直前の送信が拒否された理由。 */
  rejection: RejectionCode | null
  /** より古いメッセージ。 */
  older: MoreState
  /**
   * 復帰の取得(切断中のメッセージの取得)が、認証の拒否のほかの拒否を受けた理由(C-30)。
   * メッセージの並びに、欠けが残りうることを示す。次の復帰と、会話を開き直したときに、消える。
   */
  catchUpRejection: RejectionCode | null
}

export type ChatState = {
  /** 端末の表示言語。ログイン状態に依らない(D-13)。 */
  displayLanguage: DisplayLanguage
  session: SessionState
  /**
   * 切断している(リアルタイムの配信を受け取れない。C-28)。復帰するまで、真である。
   * ログインしていない間は、偽である。続けて失敗した回数と、復帰の進み具合は、ui には渡さない(ui が要るのは、切断の表示を示すかどうかだけである)。
   */
  disconnected: boolean
  /** 会話の一覧。ログインしていない間は、最初の値を持ち、ui は、示さない。 */
  conversations: ConversationListState
  peerSearch: PeerSearch
  conversation: Conversation | null
  /**
   * 会話を共有する相手の、プレゼンス。キーは、相手の識別名(登録した通り)である。保持していない相手は、
   * キーを持たない(PS-D4)。ログインしていない間は、空である(C-1)。
   */
  presences: ReadonlyMap<string, Presence>
}
