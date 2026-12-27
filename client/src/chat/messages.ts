import type { Message } from './types';

// mergeMessages は、1つの会話のメッセージに、incoming を合わせる(MSG-19)。
//
// 同じ順序のメッセージが、既にあれば、加えない。届いた順に依らず、順序の昇順に並べる(MSG-18)。
// 加えるものがない場合は、current を、そのまま返す。
export function mergeMessages(current: readonly Message[], incoming: readonly Message[]): readonly Message[] {
  const positions = new Set(current.map((message) => message.position));
  const added: Message[] = [];
  for (const message of incoming) {
    if (positions.has(message.position)) continue;
    positions.add(message.position);
    added.push(message);
  }
  if (added.length === 0) return current;
  return [...current, ...added].sort((a, b) => a.position - b.position);
}
