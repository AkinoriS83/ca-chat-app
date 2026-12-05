// 通信の形式(生成した型)の値を、検査して、application の型に詰め替える。
// 応答とイベントは、形式に合わないことがありうる(中継の応答、版の食い違いなど)ため、形を確かめる。
import type {
  ConversationEntry,
  DisplayLanguage,
  InputField,
  Message,
  Profile,
  RejectionCode,
  UserProfile,
} from '../application/model'
import type { SessionInfo } from '../application/port/authApi'
import type { ResolvedConversation } from '../application/port/chatApi'
import type { ConversationPresence, ProfileChange } from '../application/port/realtimeChannel'
import type { components } from './generated/openapi'

type WireMessage = components['schemas']['Message']
type WireProfile = components['schemas']['Profile']
type WireFoundUser = components['schemas']['FoundUser']
type WireProfileEvent = components['schemas']['ProfileEvent']
type WireErrorCode = components['schemas']['ErrorCode']
type WireInputField = components['schemas']['InputField']
type WireUserProfile = components['schemas']['UserProfile']
type WireSession = components['schemas']['Session']
type WireConversationSummary = components['schemas']['ConversationSummary']
type WirePresence = components['schemas']['Presence']

/** ログイン状態の識別子を添える、要求ヘッダーの名前(ADR-014)。サーバー(httpapi)と、同じ値を持つ。 */
export const sessionIdHeader = 'X-Session-Id'

/**
 * 端末の表示言語を表す、通信の形式の値(要求の本文の displayLanguage。ADR-027)。
 * サーバー(domain の ParseDisplayLanguage)と、同じ値を持つ。食い違いは、E2Eテストが検出する。
 */
const wireDisplayLanguages: Record<DisplayLanguage, string> = {
  ja: 'ja',
  en: 'en',
}

/** 端末の表示言語を、通信の形式の値に詰め替える。 */
export function toWireDisplayLanguage(language: DisplayLanguage): string {
  return wireDisplayLanguages[language]
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value)
}

// 受け付ける日時の形: YYYY-MM-DDThh:mm:ss、省いてよい小数(1〜9桁)、Z。サーバーは、協定世界時(Z)で返す。
// 時刻の基準との差(±hh:mm)を伴う形は、受け付けない(サーバーが返さない形のための、計算を持たない)。
const wireDateTime = /^(\d{4})-(\d{2})-(\d{2})T(\d{2}):(\d{2}):(\d{2})(?:\.(\d{1,9}))?Z$/

/**
 * 日時の文字列を、協定世界時の起点からのマイクロ秒にする(ADR-032)。読めない文字列は、undefined とする。
 * 小数を含む文字列を、Date に渡さない(ミリ秒までに、丸められる)。秒までを Date.UTC で求め、小数の
 * 先頭の6桁を足す。
 */
export function toMicros(text: string): number | undefined {
  const match = wireDateTime.exec(text)
  if (!match) {
    return undefined
  }
  const [, year, month, day, hour, minute, second, fraction = ''] = match.map((part) => part ?? '')
  const fields = [year, month, day, hour, minute, second].map(Number)
  const [y = 0, mo = 0, d = 0, h = 0, mi = 0, se = 0] = fields
  if (mo < 1 || mo > 12 || d < 1 || d > 31 || h > 23 || mi > 59 || se > 59) {
    return undefined
  }
  const millis = Date.UTC(y, mo - 1, d, h, mi, se)
  // 日付の繰り上がり(2月30日など)は、読めない日時とする。
  if (new Date(millis).getUTCDate() !== d) {
    return undefined
  }
  const micros = millis * 1000 + Number(fraction.padEnd(6, '0').slice(0, 6))
  return Number.isSafeInteger(micros) ? micros : undefined
}

/**
 * 値が、通信の形式の Message であるかを返す。送信の日時が、日時として読めることも確かめる。
 * 並びの基準を、数値に直せない項目を、一覧に置けないためである(連番が整数でない場合と、同じ扱い)。
 */
export function isWireMessage(value: unknown): value is WireMessage {
  if (!isRecord(value)) {
    return false
  }
  const { conversationId, own, seq, sendId, body, sentAt } = value
  return (
    isConversationId(conversationId) &&
    typeof own === 'boolean' &&
    typeof seq === 'number' &&
    Number.isSafeInteger(seq) &&
    typeof sendId === 'string' &&
    typeof body === 'string' &&
    typeof sentAt === 'string' &&
    toMicros(sentAt) !== undefined
  )
}

/** 通信の形式の Message を、application の Message に詰め替える。 */
export function toMessage(wire: WireMessage): Message {
  return {
    seq: wire.seq,
    conversationId: wire.conversationId,
    own: wire.own,
    sendId: wire.sendId,
    body: wire.body,
    sentAt: wire.sentAt,
    sentAtMicros: toMicros(wire.sentAt) ?? 0,
  }
}

/** 値が、通信の形式の UserProfile であるかを返す。 */
export function isWireUserProfile(value: unknown): value is WireUserProfile {
  return isRecord(value) && typeof value.handle === 'string' && typeof value.displayName === 'string'
}

/** 通信の形式の UserProfile を、application の UserProfile に詰め替える。識別名と表示名だけを写す。 */
export function toUserProfile(wire: WireUserProfile): UserProfile {
  return { handle: wire.handle, displayName: wire.displayName }
}

/**
 * 値が、会話の識別子として扱える文字列であるかを返す。形式(UUID)は、確かめない。端末は、解釈せず、届いた値を、
 * そのまま使う(サーバーが、指定を受けたときに確かめる。ADR-048)。空の文字列は、会話を指さないため、除く。
 */
function isConversationId(value: unknown): value is string {
  return typeof value === 'string' && value !== ''
}

/** 値が、プロフィールの番号(正の整数)であるかを返す(ADR-049)。 */
function isRevision(value: unknown): value is number {
  return typeof value === 'number' && Number.isSafeInteger(value) && value > 0
}

/** 値が、通信の形式の Profile(番号を持つプロフィール)であるかを返す。 */
export function isWireProfile(value: unknown): value is WireProfile {
  return isRecord(value) && isRevision(value.revision) && isWireUserProfile(value)
}

/** 通信の形式の Profile を、application の Profile に詰め替える。識別名、表示名、番号だけを写す。 */
export function toProfile(wire: WireProfile): Profile {
  return { handle: wire.handle, displayName: wire.displayName, revision: wire.revision }
}

/**
 * 値が、相手を特定するの応答(FoundUser)であるかを返す。会話の識別子と番号は、ともに持つか、ともに持たない。
 * 一方だけを持つ応答は、形式に合わないものとする。
 */
export function isWireFoundUser(value: unknown): value is WireFoundUser {
  if (!isRecord(value)) {
    return false
  }
  const { conversationId, revision } = value
  if (!isWireUserProfile(value)) {
    return false
  }
  if (conversationId === undefined && revision === undefined) {
    return true
  }
  return isConversationId(conversationId) && isRevision(revision)
}

/** 通信の形式の FoundUser を、相手の特定の結果に詰め替える。 */
export function toFoundPeer(wire: WireFoundUser): {
  peer: UserProfile
  conversation: { conversationId: string; revision: number } | null
} {
  const peer = toUserProfile(wire)
  return wire.conversationId !== undefined && wire.revision !== undefined
    ? { peer, conversation: { conversationId: wire.conversationId, revision: wire.revision } }
    : { peer, conversation: null }
}

/**
 * 値が、MessageList の、会話の識別子と相手(成立した会話の応答)として、形式に合うかを返す。
 * ともに持つか、ともに持たない。一方だけを持つ応答は、形式に合わないものとする。
 */
export function isWireResolvedConversation(list: Record<string, unknown>): boolean {
  const { conversationId, peer } = list
  if (conversationId === undefined && peer === undefined) {
    return true
  }
  return isConversationId(conversationId) && isWireProfile(peer)
}

/** isWireResolvedConversation で確かめた MessageList から、成立した会話を取り出す。 */
export function toResolvedConversation(list: Record<string, unknown>): ResolvedConversation {
  const { conversationId, peer } = list
  return isConversationId(conversationId) && isWireProfile(peer) ? { conversationId, peer: toProfile(peer) } : null
}

/** 値が、通信の形式の Presence であるかを返す。 */
export function isWirePresence(value: unknown): value is WirePresence {
  return isRecord(value) && isConversationId(value.conversationId) && typeof value.online === 'boolean'
}

/** 通信の形式の Presence を、application の ConversationPresence に詰め替える(ADR-040、ADR-048)。 */
export function toConversationPresence(wire: WirePresence): ConversationPresence {
  return { conversationId: wire.conversationId, presence: wire.online ? 'online' : 'offline' }
}

/** 値が、プロフィールの変更の配信(ProfileEvent)の中身として、形式に合うかを返す。conversationId は、省いてよい。 */
export function isWireProfileEvent(value: Record<string, unknown>): value is WireProfileEvent & Record<string, unknown> {
  const { conversationId, profile } = value
  return isWireProfile(profile) && (conversationId === undefined || isConversationId(conversationId))
}

/** 通信の形式の ProfileEvent を、application の ProfileChange に詰め替える(ADR-049)。 */
export function toProfileChange(wire: WireProfileEvent): ProfileChange {
  return { conversationId: wire.conversationId ?? null, profile: toProfile(wire.profile) }
}

/** 値が、通信の形式の ConversationSummary であるかを返す。 */
export function isWireConversationSummary(value: unknown): value is WireConversationSummary {
  if (!isRecord(value)) {
    return false
  }
  const { conversationId, peer, lastMessageSeq, lastMessageAt } = value
  return (
    isConversationId(conversationId) &&
    isWireProfile(peer) &&
    typeof lastMessageSeq === 'number' &&
    Number.isSafeInteger(lastMessageSeq) &&
    typeof lastMessageAt === 'string' &&
    toMicros(lastMessageAt) !== undefined
  )
}

/** 通信の形式の ConversationSummary を、application の一覧の項目と、相手のプロフィールに詰め替える。 */
export function toConversationEntry(wire: WireConversationSummary): { entry: ConversationEntry; peer: Profile } {
  return {
    entry: {
      conversationId: wire.conversationId,
      lastMessageSeq: wire.lastMessageSeq,
      lastMessageAt: wire.lastMessageAt,
      lastMessageAtMicros: toMicros(wire.lastMessageAt) ?? 0,
    },
    peer: toProfile(wire.peer),
  }
}

/** 値が、通信の形式の Session であるかを返す。 */
export function isWireSession(value: unknown): value is WireSession {
  return isRecord(value) && typeof value.sessionId === 'string' && value.sessionId !== '' && isWireProfile(value.user)
}

/** 通信の形式の Session を、application の SessionInfo に詰め替える。 */
export function toSessionInfo(wire: WireSession): SessionInfo {
  return { sessionId: wire.sessionId, user: toProfile(wire.user) }
}

// 利用者に、理由を示し分ける code。ほかは、'other' とする。
const rejectionCodes: Partial<Record<WireErrorCode, RejectionCode>> = {
  invalid_body: 'invalid_body',
  invalid_input: 'invalid_input',
  invalid_peer: 'invalid_peer',
  not_found: 'not_found',
  unauthenticated: 'unauthenticated',
  invalid_fields: 'invalid_fields',
  handle_taken: 'handle_taken',
  invalid_signup_credential: 'invalid_signup_credential',
  login_failed: 'login_failed',
  rate_limited: 'rate_limited',
  invalid_secret_reset_credential: 'invalid_secret_reset_credential',
  invalid_contact_change_credential: 'invalid_contact_change_credential',
  current_secret_mismatch: 'current_secret_mismatch',
  contact_unchanged: 'contact_unchanged',
}

const inputFields: Record<WireInputField, InputField> = {
  contact: 'contact',
  handle: 'handle',
  displayName: 'displayName',
  secret: 'secret',
}

/**
 * 拒否の応答(ErrorResponse)の fields を、正しくない項目の一覧に詰め替える。
 * 項目がない場合と、知らない値は、除く。
 */
export function toInputFields(value: unknown): InputField[] {
  if (!isRecord(value) || !Array.isArray(value.fields)) {
    return []
  }
  const fields: InputField[] = []
  for (const field of value.fields) {
    if (typeof field === 'string' && Object.hasOwn(inputFields, field)) {
      fields.push(inputFields[field as WireInputField])
    }
  }
  return fields
}

/** 拒否の応答(ErrorResponse)の code を、拒否の理由に詰め替える。形式に合わなければ、undefined を返す。 */
export function toRejectionCode(value: unknown): RejectionCode | undefined {
  if (!isRecord(value) || typeof value.code !== 'string') {
    return undefined
  }
  // 一覧が持つ code だけを、詰め替える。Object から継承した名前(constructor など)は、一覧にないものとして扱う。
  return Object.hasOwn(rejectionCodes, value.code) ? rejectionCodes[value.code as WireErrorCode] : 'other'
}

/**
 * 4xx の応答を、拒否(code と fields)に詰め替える。形式に合わなければ、undefined を返す。
 * 応答の本文を読めない場合も、undefined を返す。
 */
export async function toRejection(response: Response): Promise<{ code: RejectionCode; fields: InputField[] } | undefined> {
  if (response.status < 400 || response.status >= 500) {
    return undefined
  }
  const body: unknown = await response.json()
  const code = toRejectionCode(body)
  return code ? { code, fields: toInputFields(body) } : undefined
}

/** 値が、本人の連絡先の応答(OwnContact。ADR-046)であるかを返す。 */
export function isWireOwnContact(value: unknown): value is { contact: string } {
  return isRecord(value) && typeof value.contact === 'string'
}

export { isRecord }
