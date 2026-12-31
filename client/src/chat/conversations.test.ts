import { describe, expect, it } from 'vitest';

import { later, mergeEntries, type ListEntry } from './conversations';
import { at } from './testing';

function entry(conversationId: string, n: number): ListEntry {
  return { conversationId, partnerId: `partner-${conversationId}`, lastSentAt: at(n) };
}

describe('later', () => {
  it('新しい方を返す', () => {
    expect(later(at(1), at(2))).toBe(at(2));
    expect(later(at(2), at(1))).toBe(at(2));
  });
});

describe('mergeEntries(CNV-08、CNV-10)', () => {
  it('最後の送信の日時の、新しい順に並べる', () => {
    expect(mergeEntries([entry('a', 3), entry('b', 1)], [entry('c', 2), entry('d', 4)])).toEqual([
      entry('d', 4),
      entry('a', 3),
      entry('c', 2),
      entry('b', 1),
    ]);
  });

  it('同じ日時の会話は、合わせる順に依らず、会話の識別子の降順に並べる', () => {
    const expected = [entry('c', 1), entry('b', 1), entry('a', 1)];
    expect(mergeEntries([entry('b', 1)], [entry('a', 1), entry('c', 1)])).toEqual(expected);
    expect(mergeEntries([entry('c', 1), entry('a', 1)], [entry('b', 1)])).toEqual(expected);
  });

  it('1つの会話を、1件だけにし、新しい方の日時を採る', () => {
    const current = [entry('a', 3), entry('b', 2)];
    expect(mergeEntries(current, [entry('b', 4)])).toEqual([entry('b', 4), entry('a', 3)]);
    expect(mergeEntries(current, [entry('a', 1)])).toEqual(current);
  });
});
