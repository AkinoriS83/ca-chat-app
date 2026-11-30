import type { ConversationEntry, UserProfile } from './model'

/**
 * 一覧の並びの順。最後のメッセージの日時の降順とし、同じ日時の間は、相手の識別名の、文字列としての昇順とする
 * (ADR-032、DD-12)。届いた順に、依らない。
 */
function compareEntries(a: ConversationEntry, b: ConversationEntry): number {
  if (a.lastMessageAtMicros !== b.lastMessageAtMicros) {
    return b.lastMessageAtMicros - a.lastMessageAtMicros
  }
  if (a.peer.handle === b.peer.handle) {
    return 0
  }
  return a.peer.handle < b.peer.handle ? -1 : 1
}

/**
 * 一覧に、届いた項目を統合する。会話(相手の識別名)ごとに、連番が大きい方を採る(ADR-032)。
 * 保持しているものの連番以下の項目は、捨てる(同じ並びを、そのまま返す)。
 * keepPeer が真の場合、既にある項目の、相手の表示は、変えない(完了の応答は、相手の表示名を運ばない)。
 *
 * 一覧の応答、配信、送信の完了の応答の、どれで届いた情報も、この関数で統合する(C-25)。
 */
export function mergeEntry(entries: ConversationEntry[], incoming: ConversationEntry, keepPeer = false): ConversationEntry[] {
  const existing = entries.find((e) => e.peer.handle === incoming.peer.handle)
  if (existing && existing.lastMessageSeq >= incoming.lastMessageSeq) {
    return entries
  }
  const entry = existing && keepPeer ? { ...incoming, peer: existing.peer } : incoming
  const rest = existing ? entries.filter((e) => e !== existing) : entries
  // 多くの場合、先頭に加わる。並びを保ったまま、入る位置を探す。
  const index = rest.findIndex((e) => compareEntries(entry, e) < 0)
  return index < 0 ? [...rest, entry] : [...rest.slice(0, index), entry, ...rest.slice(index)]
}

/** 複数の項目を、mergeEntry で統合する(一覧の応答)。 */
export function mergeEntries(entries: ConversationEntry[], incoming: ConversationEntry[]): ConversationEntry[] {
  return incoming.reduce((merged, entry) => mergeEntry(merged, entry), entries)
}

/** 配信の参加者2人から、自分でない方を返す。2人でない場合と、自分が、ちょうど1人でない場合は、null を返す。 */
export function peerOf(participants: UserProfile[], self: string): UserProfile | null {
  if (participants.length !== 2) {
    return null
  }
  const others = participants.filter((p) => p.handle !== self)
  return others.length === 1 ? (others[0] ?? null) : null
}
