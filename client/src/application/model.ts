// application の型。ui と、ポート(adapter が実装する)が参照する。

/**
 * 対応する言語(日本語と英語)。端末の表示言語は、このどちらかである。
 * 値は、ブラウザに保つ値と、同じである(ADR-026)。決める規則は、displayLanguage.ts にある。
 */
export type DisplayLanguage = 'ja' | 'en'

/**
 * 案内のアドレスから読み取った資格と、その種類(ADR-045)。ポート(EntryLink)が返し、画面のテストが、開くアドレスを
 * 与えるために使う。資格は、ChatApp が、状態の外に持ち、ui には渡さない。
 */
export type EntryCredential = {
  /** signup は、登録の確認、secretReset は、秘密の再設定、contactChange は、連絡先の変更の確認である。 */
  kind: 'signup' | 'secretReset' | 'contactChange'
  credential: string
}

/** 利用者。他の利用者に見せるのは、識別名と表示名だけである(RL-27)。 */
export type UserProfile = {
  /** 識別名。登録した通りの、大文字と小文字で持つ。 */
  handle: string
  /** 表示名 */
  displayName: string
}

/**
 * 番号を持つプロフィール(ADR-049)。本人と、成立した会話の相手のもの。番号が大きいものを採る(C-42)。
 * 番号 0 は、番号を持たないプロフィールである(送信の完了の応答で、成立を知った会話の相手。DD-25)。
 */
export type Profile = UserProfile & {
  /** プロフィールの番号。1 から始まり、識別名か表示名が変わるたびに増える。日時を表さない。 */
  revision: number
}

/** 保存する項目(C-43)。利用者が書き換えた項目だけを持つ。 */
export type ProfileChanges = { handle?: string; displayName?: string }

/**
 * 会話の参照(ADR-048、C-40)。成立した会話は、会話の識別子で、成立していない会話は、指定した識別名で見分ける。
 * 成立した会話と、成立していない会話は、識別名が同じでも、別のものとする。
 */
export type ConversationRef =
  | { kind: 'established'; conversationId: string }
  /** 成立していない会話。peer.handle が、指定した識別名である。 */
  | { kind: 'pending'; peer: UserProfile }

/** 完了したメッセージ。送信者の識別名と表示名は、持たない(示すときに、保持するプロフィールから引く。ADR-049)。 */
export type Message = {
  /** 会話ごとの連番。表示の並びは、この順とする(ADR-010)。 */
  seq: number
  /** 会話の識別子(ADR-048)。 */
  conversationId: string
  /** 送信者が、自分であるか(C-6)。 */
  own: boolean
  /**
   * 送信の識別子(ADR-036)。送信者が誰であっても持つ。保っている送信との対応付けは、own と、この値の、
   * 文字列の一致で判定する(C-6)。
   */
  sendId: string
  body: string
  /** 送信の日時(サーバーが保管した日時。UTC の文字列)。 */
  sentAt: string
  /** 送信の日時を、協定世界時の起点からのマイクロ秒で表した値。保管先の精度のまま、比べるために持つ(ADR-032)。 */
  sentAtMicros: number
}

/**
 * 会話の一覧の1件。会話は、会話の識別子で見分ける(ADR-048)。相手の表示は、持たない(示すときに、ChatState の
 * peerProfiles から引く。DD-24)。
 */
export type ConversationEntry = {
  conversationId: string
  /** 最後のメッセージの連番。届いた情報のうち、連番が大きい方を採る(ADR-032)。 */
  lastMessageSeq: number
  /** 最後のメッセージの、送信の日時(UTC の文字列)。 */
  lastMessageAt: string
  /** lastMessageAt を、協定世界時の起点からのマイクロ秒で表した値。並べ替えに使う。 */
  lastMessageAtMicros: number
}

/**
 * 相手のプレゼンス(ADR-040)。真偽で持たないのは、保持していないこと(undefined)を、オフラインと
 * 取り違えないためである(PS-10)。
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
  | 'invalid_secret_reset_credential'
  | 'invalid_contact_change_credential'
  | 'current_secret_mismatch'
  | 'contact_unchanged'
  | 'other'

/** 入力の項目。拒否が、正しくない項目を挙げるために使う。 */
export type InputField = 'contact' | 'handle' | 'displayName' | 'secret'

/** 登録、ログイン、秘密と連絡先の操作が、完了しなかった理由。'failed' は、完了できなかったこと(拒否ではない)を表す。 */
export type FormError = {
  code: RejectionCode | 'failed'
  /** 正しくない項目のすべて。code が invalid_fields の場合だけ。 */
  fields: InputField[]
}

/** ログインしていないときに示す画面。 */
export type SignedOutScreen = 'login' | 'signupRequest' | 'signupComplete' | 'secretResetRequest' | 'secretResetComplete'

/** ログインしていないときに示す知らせ。 */
export type SignedOutNotice =
  | 'sessionEnded'
  | 'signupRequested'
  | 'signupCompleted'
  | 'secretResetRequested'
  | 'secretResetCompleted'
  /** 案内から開いた、連絡先の変更の確認を続けるには、ログインが要る(SC-16、C-13)。 */
  | 'contactChangeLoginRequired'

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
  /** user は、本人のプロフィールである。番号が大きいものを採る(C-42)。 */
  | { kind: 'signedIn'; user: Profile; logout: 'idle' | 'pending' | 'failed' }

/** 相手の特定の状態。 */
export type PeerSearch = {
  pending: boolean
  /**
   * 特定した相手。conversation は、自分と、成立した会話がある場合の、会話の識別子と、相手のプロフィールの番号である
   * (C-18)。成立していなければ、null。
   */
  found: { peer: UserProfile; conversation: { conversationId: string; revision: number } | null } | null
  error: RejectionCode | 'failed' | null
}

/** 開いている会話の状態。 */
export type Conversation = {
  /** 会話の参照(C-40)。相手の表示は、成立した会話では peerProfiles から、成立していない会話では ref.peer から引く。 */
  ref: ConversationRef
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

/** アカウントの画面の、1つの操作の状態(C-36)。入力欄の内容は、ui の部品が持つ。 */
export type AccountAction = {
  /** 結果を待っている。 */
  pending: boolean
  error: FormError | null
  /** 完了したことを示す。 */
  done: boolean
}

/**
 * アカウントの画面の状態(C-36〜C-39)。ログインしていない間は、最初の値(閉じている)である。
 * 変更の資格は、ここには持たない(状態の外に持ち、ui に渡さない)。
 */
export type AccountState = {
  /** 右の列に示す表示。closed は、会話を示す。 */
  view: 'closed' | 'settings' | 'contactChangeConfirm'
  /**
   * 本人の、現在の連絡先(SC-23)。settings を示している間だけ、値を持つ。取得できなかった場合は、「ない」とは
   * 示さない(C-36)。保存の仕組みには、置かない。
   */
  contact: { status: 'loading' | 'loaded' | 'failed'; value: string | null }
  secretChange: AccountAction
  contactChangeRequest: AccountAction
  contactChangeConfirm: AccountAction
  /** プロフィールの保存(C-43)。 */
  profileSave: AccountAction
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
   * 成立した会話の相手の、プロフィール(DD-24)。キーは、会話の識別子である。一覧と会話にない会話の分も持つ(C-42)。
   * ログインしていない間は、空である(C-1)。
   */
  peerProfiles: ReadonlyMap<string, Profile>
  /**
   * 会話を共有する相手の、プレゼンス。キーは、会話の識別子である(C-34)。保持していない相手は、
   * キーを持たない(PS-D4)。ログインしていない間は、空である(C-1)。
   */
  presences: ReadonlyMap<string, Presence>
  /** アカウントの画面(C-36)。ログインしていない間は、閉じている。 */
  account: AccountState
}
