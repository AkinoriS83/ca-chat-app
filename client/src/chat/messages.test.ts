import { describe, expect, it } from 'vitest';

import { mergeMessages } from './messages';
import type { Message } from './types';

function message(position: number, body = ''): Message {
  return { conversationId: 'conv', position, senderId: 'alice', sentAt: '2026-12-27T00:00:00.000Z', body };
}

describe('mergeMessages(MSG-18、MSG-19)', () => {
  it('順序の昇順に並べる', () => {
    const merged = mergeMessages([message(2), message(4)], [message(5), message(1), message(3)]);
    expect(merged.map((item) => item.position)).toEqual([1, 2, 3, 4, 5]);
  });

  it('同じ順序のメッセージが、既にあれば、加えない', () => {
    const current = [message(1, '先')];
    const merged = mergeMessages(current, [message(1, '後'), message(2), message(2)]);
    expect(merged).toEqual([message(1, '先'), message(2)]);
  });

  it('加えるものがない場合は、元の並びを、そのまま返す', () => {
    const current = [message(1)];
    expect(mergeMessages(current, [message(1)])).toBe(current);
    expect(mergeMessages(current, [])).toBe(current);
  });
});
