// 状態と手順(ADR-0002)。Svelte と、ブラウザの通信の機能に依らない。
//
// 操作する利用者と、開いている会話の状態を持ち、示すメッセージの決め方(MSG-19)、送信の識別子と送り直し(MSG-08)、
// 応答を待つ時間(CMN-08)を担う。通信は、Transport を通して行う。

import { mergeMessages } from './messages';
import { noticeFor, withTimeout, type Notice } from './request';
import type { Message, Stream, Transport } from './types';
import { fixedUsers, type User } from './users';

// ConversationState は、開いている会話について、画面が示すもの。
export interface ConversationState {
  partner: User;
  // status は、会話を開く操作の進み具合。opening は、応答を待つ間、failed は、完了しなかった場合である。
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
  // users は、選べる利用者(仮実装、AUTH-01)。
  users: readonly User[];
  // actor は、操作する利用者(仮実装、AUTH-02)。配信の接続が成り立つまでは、null である。
  actor: User | null;
  connecting: boolean;
  // connectFailed は、配信の接続が、成り立たなかったことを示す。
  connectFailed: boolean;
  // partners は、選べる相手(仮実装、CNV-01)。自分を除く、固定ユーザーである。
  partners: readonly User[];
  conversation: ConversationState | null;
}

export interface Chat {
  getState(): ChatState;
  // 状態が変わるたびに、listener を呼ぶ。戻り値は、やめるための関数である。
  subscribe(listener: (state: ChatState) => void): () => void;
  // 利用者を選ぶ。配信の接続が成り立った時点で、完了する。選んだ後は、変えられない(AUTH-02)。
  selectUser(userId: string): void;
  // 相手を選んで、会話を開く(開き直す)。
  openConversation(partnerId: string): void;
  setDraft(text: string): void;
  send(): void;
  // 過去へ遡る(MSG-15)。
  loadOlder(): void;
}

export interface ChatDeps {
  transport: Transport;
  // newSendId は、送信の識別子を作る(MSG-08)。
  newSendId: () => string;
}

// 要求が、利用者の操作(会話を開く)の一部か、利用者の操作でない(届いたメッセージ、識別子が分かった時)か。
// 完了しなかった場合の表示が、異なる。
type Origin = 'open' | 'background';

export function createChat({ transport, newSendId }: ChatDeps): Chat {
  let state: ChatState = {
    users: fixedUsers,
    actor: null,
    connecting: false,
    connectFailed: false,
    partners: [],
    conversation: null,
  };
  const listeners = new Set<(state: ChatState) => void>();

  // --- 画面に示さない値。

  // stream は、成り立った、配信の接続。
  let stream: Stream | null = null;
  // generation は、会話の世代。会話を開くたびに進め、前の会話についての、要求の結果を捨てる。
  let generation = 0;
  // conversationId は、開いている会話の識別子。成立していない、または、まだ分からない間は、null である。
  let conversationId: string | null = null;
  // finding は、会話を求める要求の、応答を待つ間、true である。
  let finding = false;
  // arrivedWhileFinding は、会話を求めている間に、メッセージが届いたことを示す。
  let arrivedWhileFinding = false;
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

  function selectUser(userId: string): void {
    if (state.actor !== null || state.connecting) return;
    const user = state.users.find((candidate) => candidate.id === userId);
    if (user === undefined) return;

    update({ connecting: true, connectFailed: false });
    const opening = transport.openStream(user.id, (message) => {
      if (stream === opening) receive(message);
    });
    void withTimeout(opening.opened).then((outcome) => {
      if (outcome.kind !== 'ok') {
        // 成り立たなかった接続は、閉じる。表示の後に成り立った接続を、残さないためである。
        opening.close();
        update({ connecting: false, connectFailed: true });
        return;
      }
      stream = opening;
      update({
        actor: user,
        connecting: false,
        partners: state.users.filter((candidate) => candidate.id !== user.id),
      });
    });
  }

  function openConversation(partnerId: string): void {
    const actor = state.actor;
    const partner = state.partners.find((candidate) => candidate.id === partnerId);
    if (actor === null || partner === undefined) return;

    generation += 1;
    conversationId = null;
    // 送り直しのための、送信の識別子を捨てる。保つと、同じ識別子を、別の会話への送信に使うことになる。
    retry = null;
    update({
      conversation: {
        partner,
        status: 'opening',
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
    find(actor, partner, 'open');
  }

  // find は、相手との会話を求める。成立していれば、識別子を採り、履歴を求める。
  function find(actor: User, partner: User, origin: Origin): void {
    const gen = generation;
    finding = true;
    arrivedWhileFinding = false;
    void withTimeout(transport.findConversation(actor.id, partner.id)).then((outcome) => {
      if (gen !== generation) return;
      finding = false;
      if (outcome.kind !== 'ok') {
        // 求めている間に、送信の完了で、会話の識別子が分かっていれば、この要求の結果は、要らない。
        // 履歴は、識別子を採った時に、求めている。
        if (conversationId !== null) return;
        incomplete(origin, noticeFor('find', outcome));
        return;
      }
      if (outcome.value !== null) {
        adopt(actor, outcome.value, origin);
        return;
      }
      // 成立していない。メッセージのない会話を示す。
      updateConversation({ status: 'open' });
      // 求めている間に、メッセージが届いた場合は、もう1度、求め直す。
      // 応答より後に、成立した会話のメッセージを、欠かさないためである。
      if (arrivedWhileFinding) find(actor, partner, 'background');
    });
  }

  // adopt は、分かった会話の識別子を採り、履歴を求める。
  function adopt(actor: User, id: string, origin: Origin): void {
    if (conversationId !== null) return;
    conversationId = id;
    const gen = generation;
    void withTimeout(transport.readHistory(actor.id, id, null)).then((outcome) => {
      if (gen !== generation) return;
      if (outcome.kind !== 'ok') {
        incomplete(origin, noticeFor('history', outcome));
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

  // incomplete は、会話を求める要求と、履歴の取得が、完了しなかったことを示す。
  function incomplete(origin: Origin, notice: Notice): void {
    if (origin === 'open') {
      updateConversation({ status: 'failed', notice });
      return;
    }
    // 利用者の操作でない要求は、符号に依らず、取得できなかったことを示す。
    updateConversation({ historyLost: true });
  }

  // receive は、届いたメッセージを扱う(MSG-14)。
  function receive(message: Message): void {
    const actor = state.actor;
    const conversation = state.conversation;
    if (actor === null || conversation === null || conversation.status === 'failed') return;
    if (conversationId !== null) {
      // 開いている会話のメッセージだけを、合わせる。ほかは、捨てる。
      if (message.conversationId === conversationId) updateConversation({ messages: merge([message]) });
      return;
    }
    // 会話の識別子が、分からない。届いた内容からは、開いている会話のものかを、見分けられないため、会話を求め直す。
    if (finding) {
      arrivedWhileFinding = true;
      return;
    }
    find(actor, conversation.partner, 'background');
  }

  function setDraft(text: string): void {
    const conversation = state.conversation;
    if (conversation === null || conversation.status !== 'open' || conversation.sending) return;
    updateConversation({ draft: text });
  }

  function send(): void {
    const actor = state.actor;
    const conversation = state.conversation;
    if (actor === null || conversation === null || conversation.status !== 'open' || conversation.sending) return;

    const gen = generation;
    // 本文は、送る前に検証しない。正は、サーバーである。
    const body = conversation.draft;
    // 本文を変えずに送り直すときは、同じ送信の識別子を添える(MSG-08)。
    const sendId = retry !== null && retry.body === body ? retry.sendId : newSendId();
    const target = conversationId !== null ? { conversationId } : { partnerId: conversation.partner.id };
    updateConversation({ sending: true, sendNotice: null });
    void withTimeout(transport.sendMessage(actor.id, target, sendId, body)).then((outcome) => {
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
      if (conversationId === null) adopt(actor, message.conversationId, 'background');
      updateConversation({ sending: false, draft: '' });
      if (message.conversationId === conversationId) updateConversation({ messages: merge([message]) });
    });
  }

  function loadOlder(): void {
    const actor = state.actor;
    const conversation = state.conversation;
    const id = conversationId;
    if (actor === null || conversation === null || id === null) return;
    if (conversation.status !== 'open' || conversation.loadingOlder || conversation.hasMore !== true) return;
    // 示しているうちの、最も古いメッセージの順序を、起点とする。
    const oldest = conversation.messages[0];
    if (oldest === undefined) return;

    const gen = generation;
    updateConversation({ loadingOlder: true, notice: null });
    void withTimeout(transport.readHistory(actor.id, id, oldest.position)).then((outcome) => {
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

  return {
    getState: () => state,
    subscribe(listener) {
      listeners.add(listener);
      return () => {
        listeners.delete(listener);
      };
    },
    selectUser,
    openConversation,
    setDraft,
    send,
    loadOlder,
  };
}
