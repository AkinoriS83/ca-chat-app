// 会話を扱う、状態と手順の口(ADR-0002)。Svelte と、ブラウザの通信の機能に依らない。
//
// 会話の一覧(list.ts)と、開いている会話(conversation.ts)をまとめ、相手の特定(CNV-01)と、届いた内容の振り分け(MSG-14)を担う。
// 相手のプロフィールは、相手ごとに、最後に得た1つだけを、ここで持ち、どの箇所にも、それを示す(AUTH-44)。
// 1回のログインに、1つ作り、ログイン状態が無効になれば、捨てる(app.ts)。

import { createConversation, type HeldConversation } from './conversation';
import { createList, type HeldList } from './list';
import { createRequests, noticeFor, type Notice } from './request';
import { createStore } from './store';
import type { Delivery, ListedConversation, Profile, Transport } from './types';

// ConversationState は、開いている会話について、画面が示すもの。
export type ConversationState = Omit<HeldConversation, 'partnerId'> & { partner: Profile };

// ListState は、会話の一覧について、画面が示すもの。並びは、HeldList の entries と、同じである。
export type ListState = Omit<HeldList, 'entries'> & { conversations: readonly ListedConversation[] };

// FindState は、相手の特定の状態。
interface FindState {
  // handle は、入力された、相手の識別名(CNV-01)。
  handle: string;
  // finding は、会話を求める要求の、応答を待つ間、true である。その間は、次の要求を、送らない。
  finding: boolean;
  findNotice: Notice | null;
}

// ChatState は、画面が示すもの。変わるたびに、新しい値になる。
export interface ChatState extends FindState {
  list: ListState;
  // partner は、特定した相手。
  partner: Profile | null;
  conversation: ConversationState | null;
}

export interface Chat {
  getState(): ChatState;
  // 状態が変わるたびに、listener を呼ぶ。戻り値は、やめるための関数である。
  subscribe(listener: (state: ChatState) => void): () => void;
  // 会話の一覧を求める(CNV-08)。
  loadList(): void;
  // 一覧の続きを求める(CNV-08)。
  loadMoreList(): void;
  // 完了しなかった一覧の取得を、すべて、同じ内容で、やり直す(CNV-12)。
  retryList(): void;
  // 一覧の会話を開く(CNV-09)。会話を、求めない。
  openListed(conversationId: string): void;
  setHandle(text: string): void;
  // 入力された識別名で、相手を特定する(CNV-01)。
  find(): void;
  // 特定した相手との会話を開く(開き直す)。会話を、求め直さない。
  openConversation(): void;
  setDraft(text: string): void;
  send(): void;
  // 過去へ遡る(MSG-15)。
  loadOlder(): void;
  // 届いた内容を扱う(MSG-14、CNV-10)。
  receive(delivery: Delivery): void;
  // 持っている情報と、応答を待っている要求の結果を、捨てる(AUTH-26)。以後、使わない。
  close(): void;
}

export interface ChatDeps {
  transport: Transport;
  // newSendId は、送信の識別子を作る(MSG-08)。
  newSendId: () => string;
  // me は、ログインしている利用者。
  me: Profile;
  // onLoginRequired は、要求が、ログイン状態を確かめられないことによって、拒否された時に、呼ぶ(AUTH-03)。
  onLoginRequired: () => void;
}

const initialFind: FindState = { handle: '', finding: false, findNotice: null };

export function createChat({ transport, newSendId, me, onLoginRequired }: ChatDeps): Chat {
  const requests = createRequests(onLoginRequired);
  // profiles は、相手を識別する値ごとの、最後に得たプロフィール(AUTH-44)。
  const profiles = new Map<string, Profile>();
  const list = createList({ transport, ask: requests.ask, learn, onChange: publish });
  const conversation = createConversation({
    transport,
    ask: requests.ask,
    newSendId,
    profileOf,
    onSent: (partnerId, message) => {
      list.reflect(message);
      // 開き直した時に、履歴を求められるようにする。
      if (found?.partnerId === partnerId) found = { ...found, conversationId: message.conversationId };
    },
    onChange: publish,
  });
  // search は、相手の特定の状態。
  let search = initialFind;
  // found は、特定した相手と、その相手との会話の識別子。
  let found: { partnerId: string; conversationId: string | null } | null = null;
  // arrived は、会話を求める要求の、応答を待つ間に、届いた内容。
  let arrived: Delivery[] = [];
  // state は、画面に示す形。
  const state = createStore(expose());

  // learn は、得たプロフィールを覚える。届いた順に、置き換える。画面には、続く publish で現れる。
  function learn(profile: Profile): void {
    profiles.set(profile.id, profile);
  }

  // profileOf は、最後に得たプロフィールを返す。状態が指す相手は、必ず、先に learn で覚えている。
  function profileOf(id: string): Profile {
    const profile = profiles.get(id);
    if (profile === undefined) throw new Error('プロフィールを得ていない相手を、指している');
    return profile;
  }

  // expose は、画面に示す形を作る。
  function expose(): ChatState {
    const { entries, ...listRest } = list.get();
    return {
      ...search,
      list: {
        ...listRest,
        conversations: entries.map(({ partnerId, ...rest }) => ({ ...rest, partner: profileOf(partnerId) })),
      },
      partner: found === null ? null : profileOf(found.partnerId),
      conversation: exposeConversation(conversation.get()),
    };
  }

  function exposeConversation(held: HeldConversation | null): ConversationState | null {
    if (held === null) return null;
    const { partnerId, ...rest } = held;
    return { ...rest, partner: profileOf(partnerId) };
  }

  function publish(): void {
    state.set(expose());
  }

  function updateFind(patch: Partial<FindState>): void {
    search = { ...search, ...patch };
    publish();
  }

  // partnerIn は、届いた内容の会話の、相手を識別する値を返す(MSG-14)。自分の会話でない場合は、null である。
  function partnerIn({ participantIds: [a, b] }: Delivery): string | null {
    if (a === me.id) return b;
    return b === me.id ? a : null;
  }

  function find(): void {
    if (search.finding) return;
    found = null;
    arrived = [];
    updateFind({ finding: true, findNotice: null });
    // 識別名は、送る前に検証しない。正は、サーバーである。
    requests.ask(transport.findConversation(search.handle), (outcome) => {
      const meanwhile = arrived;
      arrived = [];
      if (outcome.kind !== 'ok') {
        updateFind({ finding: false, findNotice: noticeFor('find', outcome) });
        return;
      }
      const { partner, conversationId: id } = outcome.value;
      // サーバーが会話を引いた後に、成立した会話を、メッセージのない会話として示さないために、待つ間に届いた内容を見る。
      const delivery = meanwhile.find((candidate) => partnerIn(candidate) === partner.id);
      learn(partner);
      found = { partnerId: partner.id, conversationId: id ?? delivery?.message.conversationId ?? null };
      updateFind({ finding: false });
    });
  }

  function receive(delivery: Delivery): void {
    const { message } = delivery;
    const partnerId = partnerIn(delivery);
    list.reflect(message);
    if (search.finding) arrived.push(delivery);
    if (found !== null && found.partnerId === partnerId) found = { ...found, conversationId: message.conversationId };
    conversation.receive(partnerId, message);
  }

  return {
    getState: state.get,
    subscribe: state.subscribe,
    loadList: list.load,
    loadMoreList: list.loadMore,
    retryList: list.retry,
    openListed(id) {
      const entry = list.entry(id);
      if (entry !== undefined) conversation.open(entry.partnerId, id);
    },
    setHandle: (text) => updateFind({ handle: text }),
    find,
    openConversation() {
      if (found !== null) conversation.open(found.partnerId, found.conversationId);
    },
    setDraft: conversation.setDraft,
    send: conversation.send,
    loadOlder: conversation.loadOlder,
    receive,
    close() {
      requests.close();
      list.close();
      conversation.close();
      profiles.clear();
      search = initialFind;
      found = null;
      arrived = [];
      state.close(expose());
    },
  };
}
