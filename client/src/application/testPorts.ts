// テスト用の、ポートの実装。application と ui のテストが使う。
import type { ConversationEntry, DisplayLanguage, EntryCredential, Message, UserProfile } from './model'
import type {
  AuthApi,
  CommandResult,
  CompleteSecretResetRequest,
  CompleteSignupRequest,
  LoginResult,
  SessionCheck,
  SessionInfo,
} from './port/authApi'
import type {
  ChatApi,
  ConversationListResult,
  FindPeerResult,
  HistoryResult,
  NewerResult,
  SendRequest,
  SendResult,
} from './port/chatApi'
import type { AccountApi, OwnContactResult } from './port/accountApi'
import type { DisplayLanguageStore } from './port/displayLanguageStore'
import type { EntryLink } from './port/entryLink'
import type { LanguagePreferences } from './port/languagePreferences'
import type {
  DeliveredMessage,
  RealtimeChannel,
  RealtimeConnection,
  RealtimeListener,
} from './port/realtimeChannel'
import type { SendIdSource } from './port/sendIdSource'
import type { Timer } from './port/timer'

/** 結果を、テストから、後で与えられる要求。 */
export type Pending<Request, Result> = {
  request: Request
  resolve(result: Result): void
  reject(reason: unknown): void
}

function pend<Request, Result>(calls: Pending<Request, Result>[], request: Request): Promise<Result> {
  return new Promise((resolve, reject) => {
    calls.push({ request, resolve, reject })
  })
}

export class FakeAuthApi implements AuthApi {
  readonly sessionCalls: Pending<null, SessionCheck>[] = []
  readonly loginCalls: Pending<{ contact: string; secret: string }, LoginResult>[] = []
  readonly logoutCalls: Pending<{ sessionId: string }, CommandResult>[] = []
  readonly signupCalls: Pending<{ contact: string; displayLanguage: DisplayLanguage }, CommandResult>[] = []
  readonly completeCalls: Pending<CompleteSignupRequest, CommandResult>[] = []
  readonly resetCalls: Pending<{ contact: string; displayLanguage: DisplayLanguage }, CommandResult>[] = []
  readonly resetCompleteCalls: Pending<CompleteSecretResetRequest, CommandResult>[] = []

  currentSession(): Promise<SessionCheck> {
    return pend(this.sessionCalls, null)
  }

  login(contact: string, secret: string): Promise<LoginResult> {
    return pend(this.loginCalls, { contact, secret })
  }

  logout(sessionId: string): Promise<CommandResult> {
    return pend(this.logoutCalls, { sessionId })
  }

  requestSignup(contact: string, displayLanguage: DisplayLanguage): Promise<CommandResult> {
    return pend(this.signupCalls, { contact, displayLanguage })
  }

  completeSignup(request: CompleteSignupRequest): Promise<CommandResult> {
    return pend(this.completeCalls, request)
  }

  requestSecretReset(contact: string, displayLanguage: DisplayLanguage): Promise<CommandResult> {
    return pend(this.resetCalls, { contact, displayLanguage })
  }

  completeSecretReset(request: CompleteSecretResetRequest): Promise<CommandResult> {
    return pend(this.resetCompleteCalls, request)
  }
}

export class FakeAccountApi implements AccountApi {
  readonly contactCalls: Pending<{ sessionId: string }, OwnContactResult>[] = []
  readonly secretCalls: Pending<{ sessionId: string; currentSecret: string; secret: string }, CommandResult>[] = []
  readonly changeCalls: Pending<
    { sessionId: string; currentSecret: string; contact: string; displayLanguage: DisplayLanguage },
    CommandResult
  >[] = []
  readonly confirmCalls: Pending<{ sessionId: string; credential: string }, CommandResult>[] = []

  ownContact(sessionId: string): Promise<OwnContactResult> {
    return pend(this.contactCalls, { sessionId })
  }

  changeSecret(sessionId: string, currentSecret: string, secret: string): Promise<CommandResult> {
    return pend(this.secretCalls, { sessionId, currentSecret, secret })
  }

  requestContactChange(sessionId: string, currentSecret: string, contact: string, displayLanguage: DisplayLanguage): Promise<CommandResult> {
    return pend(this.changeCalls, { sessionId, currentSecret, contact, displayLanguage })
  }

  completeContactChange(sessionId: string, credential: string): Promise<CommandResult> {
    return pend(this.confirmCalls, { sessionId, credential })
  }
}

export class FakeChatApi implements ChatApi {
  readonly peerCalls: Pending<{ sessionId: string; handle: string }, FindPeerResult>[] = []
  readonly historyCalls: Pending<{ sessionId: string; peer: string; before: number | null }, HistoryResult>[] = []
  /** 位置より後のメッセージの取得(復帰の取得。C-30)。 */
  readonly afterCalls: Pending<{ sessionId: string; peer: string; after: number }, NewerResult>[] = []
  readonly conversationCalls: Pending<{ sessionId: string; cursor: string | null }, ConversationListResult>[] = []
  readonly sendCalls: Pending<SendRequest, SendResult>[] = []

  findPeer(sessionId: string, handle: string): Promise<FindPeerResult> {
    return pend(this.peerCalls, { sessionId, handle })
  }

  listConversations(sessionId: string, cursor: string | null): Promise<ConversationListResult> {
    return pend(this.conversationCalls, { sessionId, cursor })
  }

  listMessages(sessionId: string, peer: string, before: number | null): Promise<HistoryResult> {
    return pend(this.historyCalls, { sessionId, peer, before })
  }

  listMessagesAfter(sessionId: string, peer: string, after: number): Promise<NewerResult> {
    return pend(this.afterCalls, { sessionId, peer, after })
  }

  sendMessage(request: SendRequest): Promise<SendResult> {
    return pend(this.sendCalls, request)
  }
}

export type FakeConnection = {
  sessionId: string
  listener: RealtimeListener
  closed: boolean
}

export class FakeRealtimeChannel implements RealtimeChannel {
  readonly connections: FakeConnection[] = []

  connect(sessionId: string, listener: RealtimeListener): RealtimeConnection {
    const connection: FakeConnection = { sessionId, listener, closed: false }
    this.connections.push(connection)
    return {
      close: () => {
        connection.closed = true
      },
    }
  }

  /** 最後に確立した接続。 */
  get latest(): FakeConnection {
    const connection = this.connections.at(-1)
    if (!connection) {
      throw new Error('接続が、確立されていない')
    }
    return connection
  }
}

/**
 * 案内の資格を、テストから与える。読み取ると、除く。文字列は、登録の資格として扱う(既存のテストのため)。
 */
export class FakeEntryLink implements EntryLink {
  credential: EntryCredential | null
  taken = 0

  constructor(credential: string | EntryCredential | null = null) {
    this.credential = typeof credential === 'string' ? { kind: 'signup', credential } : credential
  }

  takeEntryCredential(): EntryCredential | null {
    this.taken++
    const credential = this.credential
    this.credential = null
    return credential
  }
}

/** 言語の設定を、テストから与える。既定は、空(得られない場合と、同じ)。 */
export class FakeLanguagePreferences implements LanguagePreferences {
  languages: readonly string[]
  read = 0

  constructor(languages: readonly string[] = []) {
    this.languages = languages
  }

  preferredLanguages(): readonly string[] {
    this.read++
    return this.languages
  }
}

/**
 * ブラウザに保つ値を、テストから与える。保った値を、覚える。
 * 複数の ChatApp に、同じものを渡すと、同じブラウザの、複数の端末と、再読み込みを表せる。
 * unavailable を true にすると、保てず、読めないブラウザになる(ML-07)。
 */
export class FakeDisplayLanguageStore implements DisplayLanguageStore {
  value: string | null
  unavailable = false
  loaded = 0
  readonly saved: DisplayLanguage[] = []

  constructor(value: string | null = null) {
    this.value = value
  }

  load(): string | null {
    this.loaded++
    return this.unavailable ? null : this.value
  }

  save(language: DisplayLanguage): void {
    this.saved.push(language)
    if (!this.unavailable) {
      this.value = language
    }
  }
}

/** 時間を、テストから進める。 */
export class FakeTimer implements Timer {
  private now = 0
  private timers: { due: number; onElapsed: () => void }[] = []

  start(ms: number, onElapsed: () => void): () => void {
    const timer = { due: this.now + ms, onElapsed }
    this.timers.push(timer)
    return () => {
      this.timers = this.timers.filter((t) => t !== timer)
    }
  }

  advance(ms: number): void {
    this.now += ms
    const due = this.timers.filter((t) => t.due <= this.now)
    this.timers = this.timers.filter((t) => t.due > this.now)
    for (const timer of due) {
      timer.onElapsed()
    }
  }

  /** 待っている数。 */
  get pending(): number {
    return this.timers.length
  }
}

export class FakeSendIdSource implements SendIdSource {
  private count = 0

  next(): string {
    this.count++
    return `send-${this.count}`
  }
}

export const alice: UserProfile = { handle: 'alice', displayName: 'Alice' }
export const bob: UserProfile = { handle: 'bob', displayName: 'Bob' }
export const carol: UserProfile = { handle: 'carol', displayName: 'Carol' }

/** テストの利用者の、ログイン状態。識別子は、利用者ごとに定まる。 */
export function sessionOf(user: UserProfile): SessionInfo {
  return { sessionId: `session-${user.handle}`, user }
}

/** テストの日時の基準(2026-11-21T03:00:00Z)の、マイクロ秒。 */
const baseMicros = Date.UTC(2026, 10, 21, 3, 0, 0) * 1000

/** マイクロ秒を、サーバーが返す形の日時の文字列にする。 */
export function microsToText(micros: number): string {
  const seconds = Math.floor(micros / 1_000_000)
  const fraction = String(micros % 1_000_000).padStart(6, '0')
  return `${new Date(seconds * 1000).toISOString().slice(0, 19)}.${fraction}Z`
}

/**
 * メッセージ。送信の日時は、2026-11-21T03:04 の、連番(60で割った余り)の秒とする。sentAt と sentAtMicros は、揃える。
 * 送信の識別子は、与えなければ、端末が作る識別子(send-n)と一致しない値とする。
 */
export function message(seq: number, sender: UserProfile, body = `message ${seq}`, sendId = `other-${seq}`): Message {
  const second = seq % 60
  return {
    seq,
    sender: { handle: sender.handle, displayName: sender.displayName },
    sendId,
    body,
    sentAt: `2026-11-21T03:04:${String(second).padStart(2, '0')}.000000Z`,
    sentAtMicros: Date.UTC(2026, 10, 21, 3, 4, second) * 1000,
  }
}

/** 一覧の1件。micros は、最後のメッセージの日時の、基準からのマイクロ秒である。 */
export function entry(peer: UserProfile, seq: number, micros: number): ConversationEntry {
  const at = baseMicros + micros
  return { peer, lastMessageSeq: seq, lastMessageAt: microsToText(at), lastMessageAtMicros: at }
}

/** 配信。参加者は、識別名の昇順に並べる。sendId を与えると、メッセージの送信の識別子を、その値にする。 */
export function delivery(participants: [UserProfile, UserProfile], msg: Message, sendId?: string): DeliveredMessage {
  const sorted = [...participants].sort((a, b) => (a.handle < b.handle ? -1 : a.handle > b.handle ? 1 : 0))
  return { participants: sorted, message: sendId === undefined ? msg : { ...msg, sendId } }
}

/** 約束(Promise)の結果が、application に届くまで待つ。 */
export async function settled(): Promise<void> {
  for (let i = 0; i < 5; i++) {
    await Promise.resolve()
  }
}
