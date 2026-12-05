import type { Message, Outgoing } from './model'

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

/**
 * C-6(ADR-036、RC-10): 届いたメッセージのうち、送信者が自分であり(own。識別名では判定しない。PF-15)、送信の識別子が、保っている送信(送信中、
 * 送信できなかったもの)と一致するものの、送信の識別子を返す。本文は、比べない。識別子は、文字列の一致で比べる
 * (端末が作る識別子は、小文字であり、サーバーが、小文字に揃えて返す値と、一致する)。どの経路(履歴、遡る取得、復帰の取得、完了の応答、配信)で届いたメッセージも、この関数で判定する。
 */
export function completedSends(outgoing: Outgoing[], incoming: Message[]): string[] {
  const held = new Set(outgoing.map((o) => o.sendId))
  const completed: string[] = []
  for (const m of incoming) {
    if (m.own && held.has(m.sendId) && !completed.includes(m.sendId)) {
      completed.push(m.sendId)
    }
  }
  return completed
}
