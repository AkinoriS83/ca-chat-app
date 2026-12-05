import type { ConversationEntry } from './model'

/**
 * 一覧の並びの順。最後のメッセージの日時の降順とし、同じ日時の間は、会話の識別子の、文字列としての降順とする
 * (DD-09。サーバーの順と揃える)。届いた順と、相手の識別名に、依らない。
 */
function compareEntries(a: ConversationEntry, b: ConversationEntry): number {
  if (a.lastMessageAtMicros !== b.lastMessageAtMicros) {
    return b.lastMessageAtMicros - a.lastMessageAtMicros
  }
  if (a.conversationId === b.conversationId) {
    return 0
  }
  return a.conversationId < b.conversationId ? 1 : -1
}

/**
 * 一覧に、届いた項目を統合する。会話(会話の識別子)ごとに、連番が大きい方を採る(ADR-032、C-25)。
 * 保持しているものの連番以下の項目は、捨てる(同じ並びを、そのまま返す)。
 *
 * 一覧の応答、配信、送信の完了の応答の、どれで届いた情報も、この関数で統合する(C-25)。
 */
export function mergeEntry(entries: ConversationEntry[], incoming: ConversationEntry): ConversationEntry[] {
  const existing = entries.find((e) => e.conversationId === incoming.conversationId)
  if (existing && existing.lastMessageSeq >= incoming.lastMessageSeq) {
    return entries
  }
  const rest = existing ? entries.filter((e) => e !== existing) : entries
  // 多くの場合、先頭に加わる。並びを保ったまま、入る位置を探す。
  const index = rest.findIndex((e) => compareEntries(incoming, e) < 0)
  return index < 0 ? [...rest, incoming] : [...rest.slice(0, index), incoming, ...rest.slice(index)]
}

/** 複数の項目を、mergeEntry で統合する(一覧の応答)。 */
export function mergeEntries(entries: ConversationEntry[], incoming: ConversationEntry[]): ConversationEntry[] {
  return incoming.reduce((merged, entry) => mergeEntry(merged, entry), entries)
}

/**
 * 成立していない会話の識別名と、届いた会話の相手の識別名が、同じ利用者を指すかを返す(C-41)。
 *
 * 照合を行う箇所は、この関数だけである(DD-10)。開発者の判断が示されるまで、文字列の一致で確かめる
 * (サーバーは、識別名を、大文字と小文字を区別せずに照合する。相手が、大文字と小文字だけを変えた後に成立した会話は、
 * 対応付かない。詳細設計「レビューで確かめたい事項」1)。
 */
export function sameHandle(pending: string, delivered: string): boolean {
  return pending === delivered
}
