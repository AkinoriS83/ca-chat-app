// 会話の一覧を扱う、状態と手順(ADR-0002)。取得(CNV-08)、1件分の取得(CNV-13)、やり直し(CNV-12)、即時の反映(CNV-10)と、
// 並べ方を担う。
//
// 相手は、識別する値で指す。プロフィールは、相手ごとに1つだけを、chat.ts が持つためである(AUTH-44)。
// 開いている会話(conversation.ts)を、知らない。

import type { Ask } from './request';
import { createStore } from './store';
import type { ListedConversation, Message, Profile, Transport } from './types';

// ListEntry は、会話の一覧の1件として、状態が持つもの。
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

// HeldList は、会話の一覧の状態。
export interface HeldList {
  // entries は、最後の送信の日時が、新しい順である(CNV-08)。
  entries: readonly ListEntry[];
  // loading は、一覧(最初と、続き)の応答を待つ間、true である。その間は、次の一覧の要求を、送らない。
  loading: boolean;
  // hasMore は、続きが、残っているか。null は、最初の応答を、得ていないことを表す。
  hasMore: boolean | null;
  // failed は、完了しなかった取得(最初、続き、1件分)があることを示す。やり直して、すべてが完了するまで、保つ(CNV-12)。
  failed: boolean;
}

export interface List {
  get(): HeldList;
  // 一覧にある会話を返す。
  entry(conversationId: string): ListEntry | undefined;
  // 一覧を求める。最初の応答を得た後は、求めない(CNV-08)。
  load(): void;
  // 続きを求める(CNV-08)。
  loadMore(): void;
  // 完了しなかった取得を、すべて、同じ内容で、やり直す(CNV-12)。
  retry(): void;
  // 届いたメッセージか、送信を完了したメッセージを、反映する(CNV-10)。
  reflect(message: Message): void;
  // 持っている情報を、捨てる(AUTH-26)。
  close(): void;
}

export interface ListDeps {
  transport: Pick<Transport, 'listConversations' | 'readListedConversation'>;
  ask: Ask;
  // learn は、応答が示した、相手のプロフィールを渡す。その相手を指す前に、呼ぶ。
  learn: (profile: Profile) => void;
  // onChange は、状態が変わるたびに、呼ぶ。
  onChange: () => void;
}

// SingleRead は、完了していない、一覧の1件分の取得(CNV-13)。
interface SingleRead {
  // seen は、届いたメッセージと、送信の完了のうち、最も新しい、送信の日時。応答が、それより前の姿である場合に備えて、覚える。
  seen: string;
  waiting: boolean;
  failed: boolean;
}

const initialList: HeldList = { entries: [], loading: false, hasMore: null, failed: false };

export function createList({ transport, ask, learn, onChange }: ListDeps): List {
  const held = createStore(initialList);
  held.subscribe(onChange);
  // after は、次に求める一覧の、続きの位置を示す値。null は、最初の取得である。取得が完了した時にだけ、進める。
  let after: string | null = null;
  // pageFailed は、一覧(最初か、続き)の取得が、完了しなかったことを示す。求め直す内容は、after が示す。
  let pageFailed = false;
  // singles は、完了していない、一覧の1件分の取得。鍵は、会話の識別子である。
  const singles = new Map<string, SingleRead>();

  // update は、状態を改める。failed は、覚えている取得から、決める。
  function update(patch: Partial<Omit<HeldList, 'failed'>>): void {
    const failed = pageFailed || [...singles.values()].some((single) => single.failed);
    held.set({ ...held.get(), ...patch, failed });
  }

  // admit は、応答が示した会話を、一覧に合わせた結果を返す。
  function admit(listed: readonly ListedConversation[]): readonly ListEntry[] {
    const incoming = listed.map(({ conversationId: id, partner, lastSentAt }) => {
      learn(partner);
      const seen = singles.get(id)?.seen ?? lastSentAt;
      return { conversationId: id, partnerId: partner.id, lastSentAt: later(lastSentAt, seen) };
    });
    return mergeEntries(held.get().entries, incoming);
  }

  // readPage は、after の位置からの、一覧を求める。
  function readPage(): void {
    if (held.get().loading) return;
    update({ loading: true });
    ask(transport.listConversations(after), (outcome) => {
      if (outcome.kind !== 'ok') {
        pageFailed = true;
        update({ loading: false });
        return;
      }
      const { conversations, next } = outcome.value;
      pageFailed = false;
      after = next;
      const entries = admit(conversations);
      // 1件分の取得が、完了しなかった会話も、一覧に加わったため、求め直さない。応答を待つものは、その結果に任せる。
      for (const { conversationId: id } of conversations) {
        const single = singles.get(id);
        if (single !== undefined && single.failed && !single.waiting) singles.delete(id);
      }
      update({ entries, loading: false, hasMore: next !== null });
    });
  }

  // readSingle は、一覧の1件分を求める(CNV-13)。
  function readSingle(id: string, single: SingleRead): void {
    single.waiting = true;
    ask(transport.readListedConversation(id), (outcome) => {
      single.waiting = false;
      if (outcome.kind !== 'ok') {
        single.failed = true;
        update({});
        return;
      }
      const entries = admit([outcome.value]);
      singles.delete(id);
      update({ entries });
    });
  }

  function entry(id: string): ListEntry | undefined {
    return held.get().entries.find((candidate) => candidate.conversationId === id);
  }

  return {
    get: held.get,
    entry,
    load() {
      if (held.get().hasMore === null) readPage();
    },
    loadMore() {
      if (held.get().hasMore === true) readPage();
    },
    retry() {
      if (pageFailed) readPage();
      for (const [id, single] of singles) {
        if (single.failed && !single.waiting) readSingle(id, single);
      }
    },
    reflect({ conversationId: id, sentAt }) {
      const known = entry(id);
      if (known !== undefined) {
        update({ entries: mergeEntries(held.get().entries, [{ ...known, lastSentAt: sentAt }]) });
        return;
      }
      // 一覧にない会話は、1件分を求める。一覧の応答を待つ間も、同じである。応答は、会話の識別子で合わせる。
      const single = singles.get(id) ?? { seen: sentAt, waiting: false, failed: false };
      single.seen = later(single.seen, sentAt);
      singles.set(id, single);
      if (!single.waiting) readSingle(id, single);
    },
    close() {
      singles.clear();
      after = null;
      pageFailed = false;
      held.close(initialList);
    },
  };
}
