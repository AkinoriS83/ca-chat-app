// テスト用の、ポートの実装。application と ui のテストが使う。
import type {
  ConversationEntry,
  ConversationRef,
  DisplayLanguage,
  EntryCredential,
  Message,
  Profile,
  ProfileChanges,
  UserProfile,
} from './model'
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
  ConversationTarget,
  FindPeerResult,
  HistoryResult,
  NewerResult,
  SendRequest,
  SendResult,
} from './port/chatApi'
import type { AccountApi, OwnContactResult, ProfileSaveResult } from './port/accountApi'
import type { DisplayLanguageStore } from './port/displayLanguageStore'
import type { EntryLink } from './port/entryLink'
import type { LanguagePreferences } from './port/languagePreferences'
import type {
  ConversationPresence,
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
  readonly profileCalls: Pending<{ sessionId: string; changes: ProfileChanges }, ProfileSaveResult>[] = []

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

  saveProfile(sessionId: string, changes: ProfileChanges): Promise<ProfileSaveResult> {
    return pend(this.profileCalls, { sessionId, changes })
  }
}

export class FakeChatApi implements ChatApi {
  readonly peerCalls: Pending<{ sessionId: string; handle: string }, FindPeerResult>[] = []
  readonly historyCalls: Pending<{ sessionId: string; target: ConversationTarget; before: number | null }, HistoryResult>[] = []
  /** 位置より後のメッセージの取得(復帰の取得。C-30)。 */
  readonly afterCalls: Pending<{ sessionId: string; target: ConversationTarget; after: number }, NewerResult>[] = []
  readonly conversationCalls: Pending<{ sessionId: string; cursor: string | null }, ConversationListResult>[] = []
  readonly sendCalls: Pending<SendRequest, SendResult>[] = []

  findPeer(sessionId: string, handle: string): Promise<FindPeerResult> {
    return pend(this.peerCalls, { sessionId, handle })
  }

  listConversations(sessionId: string, cursor: string | null): Promise<ConversationListResult> {
    return pend(this.conversationCalls, { sessionId, cursor })
  }

  listMessages(sessionId: string, target: ConversationTarget, before: number | null): Promise<HistoryResult> {
    return pend(this.historyCalls, { sessionId, target, before })
  }

  listMessagesAfter(sessionId: string, target: ConversationTarget, after: number): Promise<NewerResult> {
    return pend(this.afterCalls, { sessionId, target, after })
  }

  sendMessage(request: SendRequest): Promise<SendResult> {
    return pend(this.sendCalls, request)
  }
}

export type FakeConnection = {
  sessionId: string
  listener: RealtimeListener
  closed: boolean
  /**
   * 受信を開始できたことを知らせる(C-34、C-42)。self を与えなければ、接続した利用者(ログイン状態の識別子から求める。
   * alice、bob、carol)の、テストのプロフィールとする。
   */
  ready(presences?: ConversationPresence[], self?: Profile): void
}

export class FakeRealtimeChannel implements RealtimeChannel {
  readonly connections: FakeConnection[] = []

  connect(sessionId: string, listener: RealtimeListener): RealtimeConnection {
    const connection: FakeConnection = {
      sessionId,
      listener,
      closed: false,
      ready: (presences = [], self) => listener.onReady(self ?? userOfSession(sessionId), presences),
    }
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

/** テストの利用者。プロフィールの番号は、1 とする(登録の完了の後の値。ADR-049)。 */
export const alice: Profile = { handle: 'alice', displayName: 'Alice', revision: 1 }
export const bob: Profile = { handle: 'bob', displayName: 'Bob', revision: 1 }
export const carol: Profile = { handle: 'carol', displayName: 'Carol', revision: 1 }

/** ログイン状態の識別子から、テストの利用者を求める(sessionOf の逆)。 */
function userOfSession(sessionId: string): Profile {
  const user = [alice, bob, carol].find((u) => sessionOf(u).sessionId === sessionId)
  if (!user) {
    throw new Error(`テストの利用者でない: ${sessionId}`)
  }
  return user
}

/** テストの利用者の、ログイン状態。識別子は、利用者ごとに定まる。 */
export function sessionOf(user: Profile): SessionInfo {
  return { sessionId: `session-${user.handle}`, user }
}

/**
 * 2人の間の会話の識別子。テストでは、識別名の昇順に、つないだ文字列とする(端末は、会話の識別子を、解釈しない)。
 * 同じ日時の項目の並び(DD-09)は、この文字列の降順になる。
 */
export function conversationIdOf(a: UserProfile, b: UserProfile): string {
  const [first, second] = [a.handle, b.handle].sort()
  return `conv-${first ?? ''}-${second ?? ''}`
}

/** テストの端末の利用者(alice)と、相手との会話の識別子。 */
export function conversationWith(peer: UserProfile): string {
  return conversationIdOf(alice, peer)
}

/** テストの端末の利用者(alice)と、相手との会話を、識別子で指定する(C-40)。 */
export function targetOf(peer: UserProfile): ConversationTarget {
  return { kind: 'conversation', conversationId: conversationWith(peer) }
}

/** テストの端末の利用者(alice)と、相手との、成立した会話の参照(C-40)。 */
export function refOf(peer: UserProfile): ConversationRef {
  return { kind: 'established', conversationId: conversationWith(peer) }
}

/** 相手の特定の結果。成立した会話がある(既定)か、ない(established が偽)か(C-18)。 */
export function foundPeer(peer: Profile, established = true): FindPeerResult {
  return { kind: 'found', ...foundOf(peer, established) }
}

/** 相手の特定の結果として、状態(PeerSearch の found)に示すもの。 */
export function foundOf(
  peer: Profile,
  established = true,
): { peer: UserProfile; conversation: { conversationId: string; revision: number } | null } {
  return {
    peer: { handle: peer.handle, displayName: peer.displayName },
    conversation: established ? { conversationId: conversationWith(peer), revision: peer.revision } : null,
  }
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
 * メッセージ。テストの端末の利用者は、alice とする。sender が alice であれば、自分のメッセージ(own)とし、会話は、
 * bob との会話とする(ほかの相手との会話は、conversationId を与える)。そうでなければ、alice と sender の会話とする。
 * 送信の日時は、2026-11-21T03:04 の、連番(60で割った余り)の秒とする。sentAt と sentAtMicros は、揃える。
 * 送信の識別子は、与えなければ、端末が作る識別子(send-n)と一致しない値とする。
 */
export function message(
  seq: number,
  sender: UserProfile,
  body = `message ${seq}`,
  sendId = `other-${seq}`,
  conversationId?: string,
): Message {
  const second = seq % 60
  const own = sender.handle === alice.handle
  return {
    seq,
    conversationId: conversationId ?? conversationWith(own ? bob : sender),
    own,
    sendId,
    body,
    sentAt: `2026-11-21T03:04:${String(second).padStart(2, '0')}.000000Z`,
    sentAtMicros: Date.UTC(2026, 10, 21, 3, 4, second) * 1000,
  }
}

/** 一覧の1件。会話は、alice と peer の会話である(相手は、listing のために覚える)。micros は、最後のメッセージの日時の、基準からのマイクロ秒である。 */
export function entry(peer: UserProfile, seq: number, micros: number): ConversationEntry {
  const at = baseMicros + micros
  entryPeers.set(conversationWith(peer), {
    handle: peer.handle,
    displayName: peer.displayName,
    revision: (peer as Partial<Profile>).revision ?? 1,
  })
  return { conversationId: conversationWith(peer), lastMessageSeq: seq, lastMessageAt: microsToText(at), lastMessageAtMicros: at }
}

/** entry で作った項目の、会話の相手(listing が、相手のプロフィールを添えるため)。 */
const entryPeers = new Map<string, Profile>()

/**
 * 一覧の応答の要素(項目と、相手のプロフィール)。相手は、entry で作った項目の会話の相手である。番号を持たない相手
 * (テストのファイルで作った利用者)は、番号を 1 とする。
 */
export function listing(entries: ConversationEntry[]): { entry: ConversationEntry; peer: Profile }[] {
  return entries.map((e) => {
    const peer = entryPeers.get(e.conversationId)
    if (!peer) {
      throw new Error(`entry で作っていない項目: ${e.conversationId}`)
    }
    return { entry: e, peer }
  })
}

/**
 * 配信。テストの端末の利用者は、alice とする。peer は、alice から見た相手である(participants のうち、alice でない方。
 * alice を含まなければ、2人目)。メッセージの会話は、2人の会話にする。sendId を与えると、メッセージの送信の識別子を、
 * その値にする。
 */
export function delivery(participants: [Profile, Profile], msg: Message, sendId?: string): DeliveredMessage {
  const [first, second] = participants
  const peer = first.handle === alice.handle ? second : second.handle === alice.handle ? first : second
  return {
    message: { ...msg, conversationId: conversationIdOf(first, second), sendId: sendId ?? msg.sendId },
    peer,
  }
}

/** 約束(Promise)の結果が、application に届くまで待つ。 */
export async function settled(): Promise<void> {
  for (let i = 0; i < 5; i++) {
    await Promise.resolve()
  }
}
