import type { Message, Outgoing, UserProfile } from './model'

/**
 * メッセージを、連番をキーとして加える。同じ連番のものが既にあれば、加えない。
 * 並びは、連番の順とする。届いた順には、依らない(ADR-010)。
 *
 * 履歴、完了の応答、配信のどれで届いたメッセージも、この関数で統合する。
 */
export function mergeMessage(messages: Message[], incoming: Message): Message[] {
  // 多くの場合、末尾に加わる。末尾から探す。
  let index = messages.length
  while (index > 0) {
    const previous = messages[index - 1]
    if (previous === undefined || previous.seq < incoming.seq) {
      break
    }
    if (previous.seq === incoming.seq) {
      return messages
    }
    index--
  }
  return [...messages.slice(0, index), incoming, ...messages.slice(index)]
}

/** 複数のメッセージを、mergeMessage で加える。 */
export function mergeMessages(messages: Message[], incoming: Message[]): Message[] {
  return incoming.reduce(mergeMessage, messages)
}

/** 配信の参加者が、自分と、開いている会話の相手の組に、一致するかを返す。識別名で比べる。 */
export function isBetween(participants: UserProfile[], self: string, peer: string): boolean {
  if (participants.length !== 2) {
    return false
  }
  const [first, second] = participants.map((p) => p.handle)
  return (first === self && second === peer) || (first === peer && second === self)
}

/**
 * C-6(ADR-036、RC-10): 届いたメッセージのうち、送信者が自分であり、送信の識別子が、保っている送信(送信中、
 * 送信できなかったもの)と一致するものの、送信の識別子を返す。本文は、比べない。識別子は、文字列の一致で比べる
 * (端末が作る識別子は、小文字であり、サーバーが、小文字に揃えて返す値と、一致する)。どの経路(履歴、遡る取得、復帰の取得、完了の応答、配信)で届いたメッセージも、この関数で判定する。
 */
export function completedSends(outgoing: Outgoing[], incoming: Message[], self: string): string[] {
  const held = new Set(outgoing.map((o) => o.sendId))
  const completed: string[] = []
  for (const m of incoming) {
    if (m.sender.handle === self && held.has(m.sendId) && !completed.includes(m.sendId)) {
      completed.push(m.sendId)
    }
  }
  return completed
}
