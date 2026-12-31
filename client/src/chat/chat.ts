// 会話を扱う、状態と手順(ADR-0002)。Svelte と、ブラウザの通信の機能に依らない。
//
// 会話の一覧、特定した相手、開いている会話の状態を持ち、一覧の取得と反映(CNV-08、CNV-10、CNV-12)、届いたメッセージの
// 見分け(MSG-14)、示すメッセージの決め方(MSG-19)、送信の識別子と送り直し(MSG-08)を担う。相手のプロフィールは、相手ごとに、
// 最後に得た1つだけを持ち、どの箇所にも、それを示す(AUTH-44)。1回のログインに、1つ作り、ログイン状態が無効になれば、捨てる(app.ts)。

import { later, mergeEntries, type ListEntry } from './conversations';
import { mergeMessages } from './messages';
import { isLoginRequired, noticeFor, withTimeout, type Notice, type Outcome } from './request';
import type { Delivery, ListedConversation, Message, Profile, Result, Transport } from './types';

// ConversationState は、開いている会話について、画面が示すもの。
export interface ConversationState {
  partner: Profile;
  // status は、会話を開く操作の進み具合。opening は、履歴の応答を待つ間、failed は、完了しなかった場合である。
  status: 'opening' | 'open' | 'failed';
  // messages は、順序の昇順である(MSG-18)。
  messages: readonly Message[];
  // hasMore は、より古いメッセージが、残っているか(MSG-15)。null は、履歴を取得していないことを表す。
  hasMore: boolean | null;
  loadingOlder: boolean;
  // draft は、入力された本文。
  draft: string;
  // sending は、送信の応答を待つ間、true である。その間は、次の送信を、受け付けない。
  sending: boolean;
  // notice は、会話を開く操作と、遡る操作が、完了しなかった場合に、示すこと。
  notice: Notice | null;
  // sendNotice は、送信が、完了しなかった場合に、示すこと。
  sendNotice: Notice | null;
  // historyLost は、利用者の操作でない要求が、完了しなかったことを示す。会話を開き直すまで、保つ。
  historyLost: boolean;
}

// ListState は、会話の一覧について、画面が示すもの。
export interface ListState {
  // conversations は、最後の送信の日時が、新しい順である(CNV-08)。
  conversations: readonly ListedConversation[];
  // loading は、一覧(最初と、続き)の応答を待つ間、true である。その間は、次の一覧の要求を、送らない。
  loading: boolean;
  // hasMore は、続きが、残っているか。null は、最初の応答を、得ていないことを表す。
  hasMore: boolean | null;
  // failed は、完了しなかった取得(最初、続き、1件分)があることを示す。やり直して、すべてが完了するまで、保つ(CNV-12)。
  failed: boolean;
}

// ChatState は、画面が示すもの。変わるたびに、新しい値になる。
export interface ChatState {
  list: ListState;
  // handle は、入力された、相手の識別名(CNV-01)。
  handle: string;
  // finding は、会話を求める要求の、応答を待つ間、true である。その間は、次の要求を、送らない。
  finding: boolean;
  findNotice: Notice | null;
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

// 履歴の要求が、利用者の操作(会話を開く)の一部か、利用者の操作でない(識別子が分かった時)か。
// 完了しなかった場合の表示が、異なる。
type Origin = 'open' | 'background';

// HeldState は、ChatState の元。相手を、識別する値で指す。
interface HeldState extends Omit<ChatState, 'list' | 'partner' | 'conversation'> {
  list: Omit<ListState, 'conversations'> & { entries: readonly ListEntry[] };
  partnerId: string | null;
  conversation: HeldConversation | null;
}

type HeldConversation = Omit<ConversationState, 'partner'> & { partnerId: string };

// SingleRead は、完了していない、一覧の1件分の取得(CNV-13)。
interface SingleRead {
  // seen は、届いたメッセージと、送信の完了のうち、最も新しい、送信の日時。応答が、それより前の姿である場合に備えて、覚える。
  seen: string;
  waiting: boolean;
  failed: boolean;
}

const initialState: HeldState = {
  list: { entries: [], loading: false, hasMore: null, failed: false },
  handle: '',
  finding: false,
  findNotice: null,
  partnerId: null,
  conversation: null,
};

export function createChat({ transport, newSendId, me, onLoginRequired }: ChatDeps): Chat {
  // held は、状態の元、state は、画面に示す形である。
  let held = initialState;
  // profiles は、相手を識別する値ごとの、最後に得たプロフィール(AUTH-44)。
  const profiles = new Map<string, Profile>();
  let state = expose();
  const listeners = new Set<(state: ChatState) => void>();

  // --- 画面に示さない値。

  let closed = false;
  // generation は、会話の世代。会話を開くたびに進め、前の会話についての、要求の結果を捨てる。
  let generation = 0;
  // conversationId は、開いている会話の識別子。成立していない、または、まだ分からない間は、null である。
  let conversationId: string | null = null;
  // found は、特定した相手と、その相手との会話の識別子。
  let found: { partnerId: string; conversationId: string | null } | null = null;
  // arrived は、会話を求める要求の、応答を待つ間に、届いた内容。
  let arrived: Delivery[] = [];
  // retry は、完了しなかった送信の、本文と、送信の識別子。
  let retry: { body: string; sendId: string } | null = null;
  // after は、次に求める一覧の、続きの位置を示す値。null は、最初の取得である。取得が完了した時にだけ、進める。
  let after: string | null = null;
  // pageFailed は、一覧(最初か、続き)の取得が、完了しなかったことを示す。求め直す内容は、after が示す。
  let pageFailed = false;
  // singles は、完了していない、一覧の1件分の取得。鍵は、会話の識別子である。
  const singles = new Map<string, SingleRead>();

  // profileOf は、最後に得たプロフィールを返す。held が指す相手は、必ず、先に learn で覚えている。
  function profileOf(id: string): Profile {
    const profile = profiles.get(id);
    if (profile === undefined) throw new Error('プロフィールを得ていない相手を、指している');
    return profile;
  }

  // expose は、held から、画面に示す形を作る。
  function expose(): ChatState {
    const { list, partnerId, conversation, ...rest } = held;
    const { entries, ...listRest } = list;
    return {
      ...rest,
      list: {
        ...listRest,
        conversations: entries.map(({ conversationId: id, partnerId: partner, lastSentAt }) => ({
          conversationId: id,
          partner: profileOf(partner),
          lastSentAt,
        })),
      },
      partner: partnerId === null ? null : profileOf(partnerId),
      conversation: conversation === null ? null : exposeConversation(conversation),
    };
  }

  function exposeConversation({ partnerId, ...rest }: HeldConversation): ConversationState {
    return { ...rest, partner: profileOf(partnerId) };
  }

  // learn は、得たプロフィールを覚える。届いた順に、置き換える。画面には、続く update で現れる。
  function learn(profile: Profile): void {
    profiles.set(profile.id, profile);
  }

  function update(patch: Partial<HeldState>): void {
    held = { ...held, ...patch };
    state = expose();
    for (const listener of listeners) listener(state);
  }

  function updateConversation(patch: Partial<HeldConversation>): void {
    if (held.conversation === null) return;
    update({ conversation: { ...held.conversation, ...patch } });
  }

  // updateList は、一覧の状態を改める。failed は、覚えている取得から、決める。
  function updateList(patch: Partial<Omit<HeldState['list'], 'failed'>>): void {
    const failed = pageFailed || [...singles.values()].some((single) => single.failed);
    update({ list: { ...held.list, ...patch, failed } });
  }

  function merge(incoming: readonly Message[]): readonly Message[] {
    return mergeMessages(held.conversation?.messages ?? [], incoming);
  }

  // ask は、要求の結果を、handle に渡す。捨てた後の結果と、AUTH-03 の拒否は、渡さない。
  function ask<T>(request: Promise<Result<T>>, handle: (outcome: Outcome<T>) => void): void {
    void withTimeout(request).then((outcome) => {
      if (closed) return;
      if (isLoginRequired(outcome)) {
        onLoginRequired();
        return;
      }
      handle(outcome);
    });
  }

  // isWith は、届いた内容が、自分と相手の、1on1会話のものかを返す(MSG-14)。
  function isWith(partnerId: string, { participantIds: [a, b] }: Delivery): boolean {
    return (a === me.id && b === partnerId) || (a === partnerId && b === me.id);
  }

  // --- 会話の一覧。

  // admit は、応答が示した会話を、一覧に合わせた結果を返す。
  function admit(listed: readonly ListedConversation[]): readonly ListEntry[] {
    const incoming = listed.map(({ conversationId: id, partner, lastSentAt }) => {
      learn(partner);
      const seen = singles.get(id)?.seen ?? lastSentAt;
      return { conversationId: id, partnerId: partner.id, lastSentAt: later(lastSentAt, seen) };
    });
    return mergeEntries(held.list.entries, incoming);
  }

  // readPage は、after の位置からの、一覧を求める。
  function readPage(): void {
    if (held.list.loading) return;
    updateList({ loading: true });
    ask(transport.listConversations(after), (outcome) => {
      if (outcome.kind !== 'ok') {
        pageFailed = true;
        updateList({ loading: false });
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
      updateList({ entries, loading: false, hasMore: next !== null });
    });
  }

  // readSingle は、一覧の1件分を求める(CNV-13)。
  function readSingle(id: string, single: SingleRead): void {
    single.waiting = true;
    ask(transport.readListedConversation(id), (outcome) => {
      single.waiting = false;
      if (outcome.kind !== 'ok') {
        single.failed = true;
        updateList({});
        return;
      }
      const entries = admit([outcome.value]);
      singles.delete(id);
      updateList({ entries });
    });
  }

  // reflect は、届いたメッセージか、送信を完了したメッセージを、一覧に反映する(CNV-10)。
  function reflect({ conversationId: id, sentAt }: Message): void {
    const entry = held.list.entries.find((candidate) => candidate.conversationId === id);
    if (entry !== undefined) {
      updateList({ entries: mergeEntries(held.list.entries, [{ ...entry, lastSentAt: sentAt }]) });
      return;
    }
    // 一覧にない会話は、1件分を求める。一覧の応答を待つ間も、同じである。応答は、会話の識別子で合わせる。
    const single = singles.get(id) ?? { seen: sentAt, waiting: false, failed: false };
    single.seen = later(single.seen, sentAt);
    singles.set(id, single);
    if (!single.waiting) readSingle(id, single);
  }

  function loadList(): void {
    if (held.list.hasMore === null) readPage();
  }

  function loadMoreList(): void {
    if (held.list.hasMore === true) readPage();
  }

  function retryList(): void {
    if (pageFailed) readPage();
    for (const [id, single] of singles) {
      if (single.failed && !single.waiting) readSingle(id, single);
    }
  }

  function openListed(id: string): void {
    const entry = held.list.entries.find((candidate) => candidate.conversationId === id);
    if (entry !== undefined) enter(entry.partnerId, id);
  }

  // --- 相手の特定と、会話。

  function setHandle(text: string): void {
    update({ handle: text });
  }

  function find(): void {
    if (held.finding) return;
    found = null;
    arrived = [];
    update({ finding: true, findNotice: null, partnerId: null });
    // 識別名は、送る前に検証しない。正は、サーバーである。
    ask(transport.findConversation(held.handle), (outcome) => {
      const meanwhile = arrived;
      arrived = [];
      if (outcome.kind !== 'ok') {
        update({ finding: false, findNotice: noticeFor('find', outcome) });
        return;
      }
      const { partner, conversationId: id } = outcome.value;
      // サーバーが会話を引いた後に、成立した会話を、メッセージのない会話として示さないために、待つ間に届いた内容を見る。
      const delivery = meanwhile.find((candidate) => isWith(partner.id, candidate));
      found = { partnerId: partner.id, conversationId: id ?? delivery?.message.conversationId ?? null };
      learn(partner);
      update({ finding: false, partnerId: partner.id });
    });
  }

  function openConversation(): void {
    if (found !== null) enter(found.partnerId, found.conversationId);
  }

  // enter は、相手との会話を開く。id は、会話の識別子であり、null は、成立していないことを表す。
  function enter(partnerId: string, id: string | null): void {
    generation += 1;
    conversationId = id;
    // 送り直しのための、送信の識別子を捨てる。保つと、同じ識別子を、別の会話への送信に使うことになる。
    retry = null;
    update({
      conversation: {
        partnerId,
        // 成立していなければ、メッセージのない会話を示す。
        status: conversationId === null ? 'open' : 'opening',
        messages: [],
        hasMore: null,
        loadingOlder: false,
        draft: '',
        sending: false,
        notice: null,
        sendNotice: null,
        historyLost: false,
      },
    });
    if (conversationId !== null) readLatest(conversationId, 'open');
  }

  // readLatest は、最新のメッセージからの履歴を求める(MSG-15)。
  function readLatest(id: string, origin: Origin): void {
    const gen = generation;
    ask(transport.readHistory(id, null), (outcome) => {
      if (gen !== generation) return;
      if (outcome.kind !== 'ok') {
        if (origin === 'open') updateConversation({ status: 'failed', notice: noticeFor('history', outcome) });
        // 利用者の操作でない要求は、符号に依らず、取得できなかったことを示す。
        else updateConversation({ historyLost: true });
        return;
      }
      // 応答を待つ間に届いたメッセージと、合わせる。
      updateConversation({
        status: 'open',
        messages: merge(outcome.value.messages),
        hasMore: outcome.value.hasMore,
      });
    });
  }

  // adopt は、開いている会話の、分かった識別子を採り、履歴を求める。
  function adopt(id: string): void {
    conversationId = id;
    // 開き直した時に、履歴を求められるようにする。
    if (found !== null && found.partnerId === held.conversation?.partnerId) found = { ...found, conversationId: id };
    readLatest(id, 'background');
  }

  function receive(delivery: Delivery): void {
    const { message } = delivery;
    reflect(message);
    if (held.finding) arrived.push(delivery);
    if (found !== null && isWith(found.partnerId, delivery)) found = { ...found, conversationId: message.conversationId };

    const conversation = held.conversation;
    if (conversation === null || conversation.status === 'failed') return;
    // 開いている会話の識別子が、分からなければ、参加者から見分けて、識別子を採る。
    if (conversationId === null && isWith(conversation.partnerId, delivery)) adopt(message.conversationId);
    // 開いている会話のメッセージだけを、合わせる。ほかは、一覧にだけ、反映する。
    if (message.conversationId === conversationId) updateConversation({ messages: merge([message]) });
  }

  function setDraft(text: string): void {
    const conversation = held.conversation;
    if (conversation === null || conversation.status !== 'open' || conversation.sending) return;
    updateConversation({ draft: text });
  }

  function send(): void {
    const conversation = held.conversation;
    if (conversation === null || conversation.status !== 'open' || conversation.sending) return;

    const gen = generation;
    // 本文は、送る前に検証しない。正は、サーバーである。
    const body = conversation.draft;
    // 本文を変えずに送り直すときは、同じ送信の識別子を添える(MSG-08)。
    const sendId = retry !== null && retry.body === body ? retry.sendId : newSendId();
    // 相手を指定する形では、最後に得た識別名と、識別する値の、両方を添える。相手が、識別名を変えた後に、その識別名を使う、
    // 別の利用者へ、届かないようにするためである(MSG-06)。
    const partner = profileOf(conversation.partnerId);
    const target = conversationId !== null ? { conversationId } : { partner: partner.handle, partnerId: partner.id };
    updateConversation({ sending: true, sendNotice: null });
    ask(transport.sendMessage(target, sendId, body), (outcome) => {
      // 一覧には、別の会話を開いた後に完了した送信も、反映する(CNV-10)。
      if (outcome.kind === 'ok') reflect(outcome.value);
      if (gen !== generation) return;
      if (outcome.kind !== 'ok') {
        // 入力された本文を、保つ。
        retry = { body, sendId };
        updateConversation({ sending: false, sendNotice: noticeFor('send', outcome) });
        return;
      }
      retry = null;
      const message = outcome.value;
      // 相手を指定した送信の完了で、会話の識別子が分かる。
      if (conversationId === null) adopt(message.conversationId);
      updateConversation({ sending: false, draft: '' });
      if (message.conversationId === conversationId) updateConversation({ messages: merge([message]) });
    });
  }

  function loadOlder(): void {
    const conversation = held.conversation;
    const id = conversationId;
    if (conversation === null || id === null) return;
    if (conversation.status !== 'open' || conversation.loadingOlder || conversation.hasMore !== true) return;
    // 示しているうちの、最も古いメッセージの順序を、起点とする。
    const oldest = conversation.messages[0];
    if (oldest === undefined) return;

    const gen = generation;
    updateConversation({ loadingOlder: true, notice: null });
    ask(transport.readHistory(id, oldest.position), (outcome) => {
      if (gen !== generation) return;
      if (outcome.kind !== 'ok') {
        updateConversation({ loadingOlder: false, notice: noticeFor('history', outcome) });
        return;
      }
      updateConversation({
        loadingOlder: false,
        messages: merge(outcome.value.messages),
        hasMore: outcome.value.hasMore,
      });
    });
  }

  function close(): void {
    closed = true;
    listeners.clear();
    profiles.clear();
    singles.clear();
    after = null;
    pageFailed = false;
    held = initialState;
    state = expose();
    conversationId = null;
    found = null;
    arrived = [];
    retry = null;
  }

  return {
    getState: () => state,
    subscribe(listener) {
      listeners.add(listener);
      return () => {
        listeners.delete(listener);
      };
    },
    loadList,
    loadMoreList,
    retryList,
    openListed,
    setHandle,
    find,
    openConversation,
    setDraft,
    send,
    loadOlder,
    receive,
    close,
  };
}
