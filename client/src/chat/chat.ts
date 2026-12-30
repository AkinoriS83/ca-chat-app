// 会話を扱う、状態と手順(ADR-0002)。Svelte と、ブラウザの通信の機能に依らない。
//
// 特定した相手と、開いている会話の状態を持ち、届いたメッセージの見分け(MSG-14)、示すメッセージの決め方(MSG-19)、
// 送信の識別子と送り直し(MSG-08)を担う。1回のログインに、1つ作り、ログイン状態が無効になれば、捨てる(app.ts)。

import { mergeMessages } from './messages';
import { isLoginRequired, noticeFor, withTimeout, type Notice, type Outcome } from './request';
import type { Delivery, FoundConversation, Message, Profile, Result, Transport } from './types';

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

// ChatState は、画面が示すもの。変わるたびに、新しい値になる。
export interface ChatState {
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
  setHandle(text: string): void;
  // 入力された識別名で、相手を特定する(CNV-01)。
  find(): void;
  // 特定した相手との会話を開く(開き直す)。会話を、求め直さない。
  openConversation(): void;
  setDraft(text: string): void;
  send(): void;
  // 過去へ遡る(MSG-15)。
  loadOlder(): void;
  // 届いた内容を扱う(MSG-14)。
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

const initialState: ChatState = { handle: '', finding: false, findNotice: null, partner: null, conversation: null };

export function createChat({ transport, newSendId, me, onLoginRequired }: ChatDeps): Chat {
  let state = initialState;
  const listeners = new Set<(state: ChatState) => void>();

  // --- 画面に示さない値。

  let closed = false;
  // generation は、会話の世代。会話を開くたびに進め、前の会話についての、要求の結果を捨てる。
  let generation = 0;
  // conversationId は、開いている会話の識別子。成立していない、または、まだ分からない間は、null である。
  let conversationId: string | null = null;
  // found は、特定した相手と、その相手との会話の識別子。
  let found: FoundConversation | null = null;
  // arrived は、会話を求める要求の、応答を待つ間に、届いた内容。
  let arrived: Delivery[] = [];
  // retry は、完了しなかった送信の、本文と、送信の識別子。
  let retry: { body: string; sendId: string } | null = null;

  function update(patch: Partial<ChatState>): void {
    state = { ...state, ...patch };
    for (const listener of listeners) listener(state);
  }

  function updateConversation(patch: Partial<ConversationState>): void {
    if (state.conversation === null) return;
    update({ conversation: { ...state.conversation, ...patch } });
  }

  function merge(incoming: readonly Message[]): readonly Message[] {
    return mergeMessages(state.conversation?.messages ?? [], incoming);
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

  // isWith は、届いた内容が、自分と partner の、1on1会話のものかを返す(MSG-14)。
  function isWith(partner: Profile, { participantIds: [a, b] }: Delivery): boolean {
    return (a === me.id && b === partner.id) || (a === partner.id && b === me.id);
  }

  function setHandle(text: string): void {
    update({ handle: text });
  }

  function find(): void {
    if (state.finding) return;
    found = null;
    arrived = [];
    update({ finding: true, findNotice: null, partner: null });
    // 識別名は、送る前に検証しない。正は、サーバーである。
    ask(transport.findConversation(state.handle), (outcome) => {
      const meanwhile = arrived;
      arrived = [];
      if (outcome.kind !== 'ok') {
        update({ finding: false, findNotice: noticeFor('find', outcome) });
        return;
      }
      const { partner, conversationId: id } = outcome.value;
      // サーバーが会話を引いた後に、成立した会話を、メッセージのない会話として示さないために、待つ間に届いた内容を見る。
      const delivery = meanwhile.find((candidate) => isWith(partner, candidate));
      found = { partner, conversationId: id ?? delivery?.message.conversationId ?? null };
      update({ finding: false, partner });
    });
  }

  function openConversation(): void {
    if (found === null) return;

    generation += 1;
    conversationId = found.conversationId;
    // 送り直しのための、送信の識別子を捨てる。保つと、同じ識別子を、別の会話への送信に使うことになる。
    retry = null;
    update({
      conversation: {
        partner: found.partner,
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
    if (found !== null && found.partner.id === state.conversation?.partner.id) found = { ...found, conversationId: id };
    readLatest(id, 'background');
  }

  function receive(delivery: Delivery): void {
    const { message } = delivery;
    if (state.finding) arrived.push(delivery);
    if (found !== null && isWith(found.partner, delivery)) found = { ...found, conversationId: message.conversationId };

    const conversation = state.conversation;
    if (conversation === null || conversation.status === 'failed') return;
    // 開いている会話の識別子が、分からなければ、参加者から見分けて、識別子を採る。
    if (conversationId === null && isWith(conversation.partner, delivery)) adopt(message.conversationId);
    // 開いている会話のメッセージだけを、合わせる。ほかは、捨てる。
    if (message.conversationId === conversationId) updateConversation({ messages: merge([message]) });
  }

  function setDraft(text: string): void {
    const conversation = state.conversation;
    if (conversation === null || conversation.status !== 'open' || conversation.sending) return;
    updateConversation({ draft: text });
  }

  function send(): void {
    const conversation = state.conversation;
    if (conversation === null || conversation.status !== 'open' || conversation.sending) return;

    const gen = generation;
    // 本文は、送る前に検証しない。正は、サーバーである。
    const body = conversation.draft;
    // 本文を変えずに送り直すときは、同じ送信の識別子を添える(MSG-08)。
    const sendId = retry !== null && retry.body === body ? retry.sendId : newSendId();
    // 相手を指定する形では、特定した時の識別名と、識別する値の、両方を添える。相手が、識別名を変えた後に、その識別名を使う、
    // 別の利用者へ、届かないようにするためである(MSG-06)。
    const { partner } = conversation;
    const target = conversationId !== null ? { conversationId } : { partner: partner.handle, partnerId: partner.id };
    updateConversation({ sending: true, sendNotice: null });
    ask(transport.sendMessage(target, sendId, body), (outcome) => {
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
    const conversation = state.conversation;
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
    state = initialState;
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
