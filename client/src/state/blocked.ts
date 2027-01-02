// ブロックしている相手の一覧を扱う、状態と手順(ADR-0002、BLK-10)。
//
// 相手のプロフィールを、取得した時点の値のまま持つ。相手ごとに、最後に得たもの(chat.ts)とは、別であり、ほかの箇所の表示を、
// 替えない。会話の一覧(list.ts)と、開いている会話(conversation.ts)を、知らない。

import type { Ask, Notice } from './request';
import { createStore } from './store';
import type { Partner, Transport } from './types';

// HeldBlocked は、開いている、ブロックしている相手の一覧の状態。
export interface HeldBlocked {
  // generation は、一覧の世代。一覧を開くたびに、進む。前に開いた時の、要求の結果を、捨てるために使う。
  generation: number;
  // partners は、ブロックした時点が、新しい順である。
  partners: readonly Partner[];
  // loading は、一覧(最初と、続き)の応答を待つ間、true である。その間は、次の一覧の要求を、送らない。
  loading: boolean;
  // hasMore は、続きが、残っているか。null は、最初の応答を、得ていないことを表す。
  hasMore: boolean | null;
  // failed は、最後に求めた取得(最初か、続き)が、完了しなかったことを示す。次の取得が完了するまで、保つ。
  failed: boolean;
  // notice は、一覧から行った解除が、完了しなかった場合に、示すこと。
  notice: Notice | null;
}

export interface Blocked {
  // 一覧を開いていない間は、null である。
  get(): HeldBlocked | null;
  // 一覧を開く。持っていたものを捨て、最初から求める。
  open(): void;
  // 一覧を閉じる。
  dismiss(): void;
  // 続きを求める。完了しなかった場合も、同じ続きを、求め直せる。
  loadMore(): void;
  // 解除した相手を、除く(BLK-06)。
  remove(partnerId: string): void;
  // 一覧から行った解除について、示すことを替える。generation の一覧が、開いたままでなければ、何もしない。
  setNotice(generation: number, notice: Notice | null): void;
  // 持っている情報を、捨てる(AUTH-26)。
  close(): void;
}

export interface BlockedDeps {
  transport: Pick<Transport, 'listBlockedPartners'>;
  ask: Ask;
  // onChange は、状態が変わるたびに、呼ぶ。
  onChange: () => void;
}

export function createBlocked({ transport, ask, onChange }: BlockedDeps): Blocked {
  const held = createStore<HeldBlocked | null>(null);
  held.subscribe(onChange);
  // opened は、一覧を開いた回数。閉じても、戻さない。
  let opened = 0;
  // after は、次に求める一覧の、続きの位置を示す値。null は、最初の取得である。取得が完了した時にだけ、進める。
  let after: string | null = null;
  // removed は、一覧の応答を待つ間に、解除した相手。応答が、解除より前の姿であっても、加えないためである。
  let removed = new Set<string>();

  function update(patch: Partial<HeldBlocked>): void {
    const current = held.get();
    if (current !== null) held.set({ ...current, ...patch });
  }

  function isCurrent(generation: number): boolean {
    return held.get()?.generation === generation;
  }

  // readPage は、after の位置からの、一覧を求める。
  function readPage(): void {
    const generation = opened;
    removed = new Set();
    update({ loading: true });
    ask(transport.listBlockedPartners(after), (outcome) => {
      if (!isCurrent(generation)) return;
      if (outcome.kind !== 'ok') {
        update({ loading: false, failed: true });
        return;
      }
      const { partners, next } = outcome.value;
      after = next;
      update({
        partners: [...(held.get()?.partners ?? []), ...partners.filter(({ id }) => !removed.has(id))],
        loading: false,
        hasMore: next !== null,
        failed: false,
      });
    });
  }

  return {
    get: held.get,
    open() {
      opened += 1;
      after = null;
      held.set({ generation: opened, partners: [], loading: false, hasMore: null, failed: false, notice: null });
      readPage();
    },
    dismiss: () => held.set(null),
    loadMore() {
      const current = held.get();
      if (current !== null && current.hasMore === true && !current.loading) readPage();
    },
    remove(partnerId) {
      const current = held.get();
      if (current === null) return;
      removed.add(partnerId);
      update({ partners: current.partners.filter(({ id }) => id !== partnerId) });
    },
    setNotice(generation, notice) {
      if (isCurrent(generation)) update({ notice });
    },
    close() {
      after = null;
      removed.clear();
      held.close(null);
    },
  };
}
