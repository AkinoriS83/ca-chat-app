import { describe, expect, it } from 'vitest';

import { createPresences } from './presence';
import { bob, carol } from './testing';

describe('相手のプレゼンス(PRES-05)', () => {
  it('得ていない相手は、オンラインとも、オフラインとも、示さない', () => {
    const presences = createPresences();
    presences.learn(bob.id, { online: true, revision: 1 });
    expect(presences.of(bob.id)).toBe('online');
    expect(presences.of(carol.id)).toBeNull();
  });

  it.each([
    ['小さい', 4, 'online'],
    ['等しい', 5, 'offline'],
    ['大きい', 6, 'offline'],
  ])('順を示す値が、持っている値より%s場合', (_label, revision, expected) => {
    const presences = createPresences();
    presences.learn(bob.id, { online: true, revision: 5 });
    presences.learn(bob.id, { online: false, revision });
    expect(presences.of(bob.id)).toBe(expected);
  });

  it('採らなかった値は、後の比較にも、使わない', () => {
    const presences = createPresences();
    presences.learn(bob.id, { online: true, revision: 5 });
    presences.learn(bob.id, { online: false, revision: 3 });
    presences.learn(bob.id, { online: false, revision: 4 });
    expect(presences.of(bob.id)).toBe('online');
  });

  it('比べるのは、同じ相手の値だけである', () => {
    const presences = createPresences();
    presences.learn(bob.id, { online: true, revision: 5 });
    presences.learn(carol.id, { online: false, revision: 1 });
    expect(presences.of(carol.id)).toBe('offline');
  });

  it('1人の相手の値だけを、捨てられる。捨てる前より小さい値も、採る', () => {
    const presences = createPresences();
    presences.learn(bob.id, { online: true, revision: 5 });
    presences.learn(carol.id, { online: true, revision: 5 });
    presences.drop(bob.id);
    expect(presences.of(bob.id)).toBeNull();
    expect(presences.of(carol.id)).toBe('online');
    presences.learn(bob.id, { online: false, revision: 1 });
    expect(presences.of(bob.id)).toBe('offline');
  });

  it('捨てた後は、得ていない相手になり、捨てる前より小さい値も、採る(PRES-03)', () => {
    const presences = createPresences();
    presences.learn(bob.id, { online: true, revision: 5 });
    presences.clear();
    expect(presences.of(bob.id)).toBeNull();
    presences.learn(bob.id, { online: false, revision: 1 });
    expect(presences.of(bob.id)).toBe('offline');
  });
});
