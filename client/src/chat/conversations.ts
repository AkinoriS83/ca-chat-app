import type { Profile } from './types';

// ListEntry は、会話の一覧の1件として、状態が持つもの。相手は、識別する値で指す。
// プロフィールは、相手ごとに1つだけを、chat.ts が持つためである(AUTH-44)。
export interface ListEntry {
  conversationId: string;
  partnerId: Profile['id'];
  lastSentAt: string;
}

// later は、2つの日時のうち、新しい方を返す。
export function later(a: string, b: string): string {
  return Date.parse(b) > Date.parse(a) ? b : a;
}

// compare は、最後の送信の日時の新しい順、同じ日時では、会話の識別子の降順に並べる。
function compare(a: ListEntry, b: ListEntry): number {
  const byTime = Date.parse(b.lastSentAt) - Date.parse(a.lastSentAt);
  if (byTime !== 0) return byTime;
  if (a.conversationId === b.conversationId) return 0;
  return a.conversationId < b.conversationId ? 1 : -1;
}

// mergeEntries は、会話の一覧に、incoming を合わせる(CNV-10)。
//
// 1つの会話は、1件だけになる。最後の送信の日時は、新しい方を採るため、より新しいメッセージを、既に反映している会話は、
// 移らない。
export function mergeEntries(current: readonly ListEntry[], incoming: readonly ListEntry[]): readonly ListEntry[] {
  const merged = new Map(current.map((entry) => [entry.conversationId, entry]));
  for (const entry of incoming) {
    const known = merged.get(entry.conversationId);
    const lastSentAt = known === undefined ? entry.lastSentAt : later(known.lastSentAt, entry.lastSentAt);
    merged.set(entry.conversationId, { ...entry, lastSentAt });
  }
  return [...merged.values()].sort(compare);
}
