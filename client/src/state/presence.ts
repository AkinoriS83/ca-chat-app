// 相手のプレゼンスを持つ部品(ADR-0002)。相手を識別する値ごとに、最後に得た値を、1つだけ持つ(PRES-05)。
//
// 会話の状態と手順(chat.ts)が、1つ作って持つ。会話を、知らない。

import type { PresenceValue } from './types';

// ShownPresence は、画面に示すプレゼンス。null は、得ていないことを表し、オンラインとも、オフラインとも、示さない(PRES-05)。
export type ShownPresence = 'online' | 'offline' | null;

export interface Presences {
  // learn は、取得か、変化で得た値を入れる。持っている値より古い値は、採らない。
  learn(userId: string, value: PresenceValue): void;
  of(userId: string): ShownPresence;
  // drop は、その相手の、持っている値を捨てる。以後は、得ていない相手として扱う。
  drop(userId: string): void;
  // clear は、持っている値を、すべて捨てる。
  clear(): void;
}

export function createPresences(): Presences {
  const values = new Map<string, PresenceValue>();
  return {
    learn(userId, value) {
      const known = values.get(userId);
      // 順を示す値が、等しいものは、同じプレゼンスを示す(PRES-04)ため、どちらを採っても、変わらない。
      if (known === undefined || value.revision >= known.revision) values.set(userId, value);
    },
    of(userId) {
      const value = values.get(userId);
      if (value === undefined) return null;
      return value.online ? 'online' : 'offline';
    },
    drop(userId) {
      values.delete(userId);
    },
    clear: () => values.clear(),
  };
}
