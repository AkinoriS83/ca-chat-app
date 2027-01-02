// 開いている会話を扱う、状態と手順(ADR-0002)。履歴(MSG-15)、届いたメッセージ(MSG-14、MSG-19)、送信の識別子と送り直し(MSG-08)、
// 過去へ遡ること(MSG-17)、復帰の取得の結果に替えること(RCN-03)を担う。
//
// 相手は、識別する値で指す。プロフィールは、相手ごとに1つだけを、chat.ts が持つためである(AUTH-44)。
// 会話の一覧(list.ts)を、知らない。

import { mergeMessages } from './messages';
import { noticeFor, type Ask, type Completed, type Notice, type Outcome } from './request';
import { createStore } from './store';
import type { History, Message, Partner, Profile, SendTarget, Transport } from './types';

// HeldConversation は、開いている会話の状態。
export interface HeldConversation {
  partnerId: Profile['id'];
  // conversationId は、会話の識別子。成立していない、または、まだ分からない間は、null である。
  conversationId: string | null;
  // generation は、会話の世代。会話を開くたびに(同じ会話を開き直した場合も)、進む。前の会話についての、要求の結果を
  // 捨てるためと、表示が、開き直したことを見分けるために使う。
  generation: number;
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
  // blockNotice は、相手のブロックか、解除が、完了しなかった場合に、示すこと。
  blockNotice: Notice | null;
  // historyLost は、利用者の操作でない要求が、完了しなかったことを示す。会話を開き直すまで、保つ。
  historyLost: boolean;
}

// targetOf は、開いている会話の相手への、送信と、ブロックの形を返す(MSG-05、BLK-01)。partner は、相手の、最後に得た
// プロフィールである。
//
// 相手を指定する形では、識別名と、識別する値の、両方を添える。相手が、識別名を変えた後に、その識別名を使う、別の利用者を、
// 指さないようにするためである(MSG-06)。識別名を示されなかった相手には、空の識別名を送り、サーバーの拒否に任せる。
export function targetOf({ conversationId }: HeldConversation, partner: Partner): SendTarget {
  return conversationId !== null ? { conversationId } : { partner: partner.handle ?? '', partnerId: partner.id };
}

export interface Conversation {
  // 会話を開いていない間は、null である。
  get(): HeldConversation | null;
  // 相手との会話を開く。id は、会話の識別子であり、null は、成立していないことを表す。
  open(partnerId: string, id: string | null): void;
  setDraft(text: string): void;
  // 入力された本文を、送信する。ブロックしている相手には、送信しない(BLK-08)。
  send(): void;
  // 相手のブロックと、解除について、示すことを替える。generation の会話が、開いたままでなければ、何もしない。
  setBlockNotice(generation: number, notice: Notice | null): void;
  // 過去へ遡る(MSG-15)。
  loadOlder(): void;
  // 届いたメッセージを扱う(MSG-14)。partnerId は、そのメッセージの会話の、相手である。自分の会話でない場合は、null である。
  receive(partnerId: string | null, message: Message): void;
  // 開いている会話の履歴を、取得し直したものに替える(RCN-03)。id は、その会話の識別子である。世代は、進めない。
  // 送信の状態と、入力中の本文は、保つ。応答を待っている履歴の応答は、捨てる。加えると、替えた後の履歴との間が、欠けるためである。
  replace(id: string, outcome: Completed<History>): void;
  // 開いている、成立していない会話が、id の会話として成立していたと分かった時に、識別子を採り、履歴を求める(RCN-03)。
  // 世代は、進めない。成立している会話を開いている場合は、何もしない。
  establish(id: string): void;
  // 持っている情報を、捨てる(AUTH-26)。
  close(): void;
}

export interface ConversationDeps {
  transport: Pick<Transport, 'readHistory' | 'sendMessage'>;
  ask: Ask;
  // newSendId は、送信の識別子を作る(MSG-08)。
  newSendId: () => string;
  // profileOf は、相手の、最後に得たプロフィールを返す。
  profileOf: (id: string) => Partner;
  // isBlocking は、ログインしている利用者が、相手をブロックしているかを返す。
  isBlocking: (partnerId: string) => boolean;
  // onBlocking は、相手をブロックしていることを示して、送信が拒否された時に、呼ぶ(MSG-22)。別の会話を開いた後でも、呼ぶ。
  onBlocking: (partnerId: string) => void;
  // onSent は、送信が完了した時に、相手と、メッセージを渡して、呼ぶ。別の会話を開いた後に完了した送信でも、呼ぶ。
  onSent: (partnerId: string, message: Message) => void;
  // onChange は、状態が変わるたびに、呼ぶ。
  onChange: () => void;
}

// 履歴の要求が、利用者の操作(会話を開く)の一部か、利用者の操作でない(識別子が分かった時)か。
// 完了しなかった場合の表示が、異なる。
type Origin = 'open' | 'background';

export function createConversation(deps: ConversationDeps): Conversation {
  const { transport, ask, newSendId, profileOf, isBlocking, onBlocking, onSent, onChange } = deps;
  const held = createStore<HeldConversation | null>(null);
  held.subscribe(onChange);
  // retry は、完了しなかった送信の、本文と、送信の識別子。
  let retry: { body: string; sendId: string } | null = null;
  // historyRound は、履歴の要求の回。会話を開いたまま、応答を待っている要求の結果を、捨てる時に、進める。
  let historyRound = 0;

  function update(patch: Partial<HeldConversation>): void {
    const conversation = held.get();
    if (conversation !== null) held.set({ ...conversation, ...patch });
  }

  function merge(incoming: readonly Message[]): readonly Message[] {
    return mergeMessages(held.get()?.messages ?? [], incoming);
  }

  // isCurrent は、generation の会話が、開いたままかを返す。
  function isCurrent(generation: number): boolean {
    return held.get()?.generation === generation;
  }

  // askHistory は、開いている会話の履歴を求める。別の会話を開いた後と、履歴を替えた後に届いた結果は、捨てる。
  function askHistory(id: string, before: number | null, handle: (outcome: Outcome<History>) => void): void {
    const generation = held.get()?.generation ?? 0;
    const round = historyRound;
    ask(transport.readHistory(id, before), (outcome) => {
      if (isCurrent(generation) && round === historyRound) handle(outcome);
    });
  }

  function open(partnerId: string, id: string | null): void {
    // 送り直しのための、送信の識別子を捨てる。保つと、同じ識別子を、別の会話への送信に使うことになる。
    retry = null;
    held.set({
      partnerId,
      conversationId: id,
      generation: (held.get()?.generation ?? 0) + 1,
      // 成立していなければ、メッセージのない会話を示す。
      status: id === null ? 'open' : 'opening',
      messages: [],
      hasMore: null,
      loadingOlder: false,
      draft: '',
      sending: false,
      notice: null,
      sendNotice: null,
      blockNotice: null,
      historyLost: false,
    });
    if (id !== null) readLatest(id, 'open');
  }

  // readLatest は、最新のメッセージからの履歴を求める(MSG-15)。
  function readLatest(id: string, origin: Origin): void {
    askHistory(id, null, (outcome) => {
      if (outcome.kind !== 'ok') {
        if (origin === 'open') update({ status: 'failed', notice: noticeFor('history', outcome) });
        // 利用者の操作でない要求は、符号に依らず、取得できなかったことを示す。
        else update({ historyLost: true });
        return;
      }
      // 応答を待つ間に届いたメッセージと、合わせる。
      update({
        status: 'open',
        messages: merge(outcome.value.messages),
        hasMore: outcome.value.hasMore,
      });
    });
  }

  // adopt は、開いている会話の、分かった識別子を採り、履歴を求める。
  function adopt(id: string): void {
    update({ conversationId: id });
    readLatest(id, 'background');
  }

  // add は、開いている会話のメッセージであれば、合わせる。
  function add(message: Message): void {
    if (held.get()?.conversationId === message.conversationId) update({ messages: merge([message]) });
  }

  function receive(partnerId: string | null, message: Message): void {
    const conversation = held.get();
    if (conversation === null || conversation.status === 'failed') return;
    // 開いている会話の識別子が、分からなければ、相手から見分けて、識別子を採る。
    if (conversation.conversationId === null && conversation.partnerId === partnerId) adopt(message.conversationId);
    add(message);
  }

  function setDraft(text: string): void {
    const conversation = held.get();
    if (conversation === null || conversation.status !== 'open' || conversation.sending) return;
    update({ draft: text });
  }

  function send(): void {
    const conversation = held.get();
    if (conversation === null || conversation.status !== 'open' || conversation.sending) return;
    if (isBlocking(conversation.partnerId)) return;

    const { generation, partnerId } = conversation;
    // 本文は、送る前に検証しない。正は、サーバーである。
    const body = conversation.draft;
    // 本文を変えずに送り直すときは、同じ送信の識別子を添える(MSG-08)。
    const sendId = retry !== null && retry.body === body ? retry.sendId : newSendId();
    const target = targetOf(conversation, profileOf(partnerId));
    update({ sending: true, sendNotice: null });
    ask(transport.sendMessage(target, sendId, body), (outcome) => {
      if (outcome.kind === 'ok') onSent(partnerId, outcome.value);
      if (outcome.kind === 'rejected' && outcome.code === 'blocking') onBlocking(partnerId);
      if (!isCurrent(generation)) return;
      if (outcome.kind !== 'ok') {
        // 入力された本文を、保つ。
        retry = { body, sendId };
        update({ sending: false, sendNotice: noticeFor('send', outcome) });
        return;
      }
      retry = null;
      const message = outcome.value;
      // 相手を指定した送信の完了で、会話の識別子が分かる。
      if (held.get()?.conversationId === null) adopt(message.conversationId);
      update({ sending: false, draft: '' });
      add(message);
    });
  }

  function loadOlder(): void {
    const conversation = held.get();
    if (conversation === null || conversation.conversationId === null) return;
    if (conversation.status !== 'open' || conversation.loadingOlder || conversation.hasMore !== true) return;
    // 示しているうちの、最も古いメッセージの順序を、起点とする。
    const oldest = conversation.messages[0];
    if (oldest === undefined) return;

    update({ loadingOlder: true, notice: null });
    askHistory(conversation.conversationId, oldest.position, (outcome) => {
      if (outcome.kind !== 'ok') {
        update({ loadingOlder: false, notice: noticeFor('history', outcome) });
        return;
      }
      update({
        loadingOlder: false,
        messages: merge(outcome.value.messages),
        hasMore: outcome.value.hasMore,
      });
    });
  }

  function replace(id: string, outcome: Completed<History>): void {
    historyRound += 1;
    // 履歴の取得が、完了しなかったことの表示は、やめる。
    const replaced = { conversationId: id, loadingOlder: false, historyLost: false };
    if (outcome.kind !== 'ok') {
      // 会話を開く操作が、拒否された場合と、同じ状態にする(MSG-16)。
      update({ ...replaced, status: 'failed', messages: [], hasMore: null, notice: noticeFor('history', outcome) });
      return;
    }
    const { messages, hasMore } = outcome.value;
    // 取得したのは、その時点の、最も新しいメッセージである。それより後の順序は、取得より後に保管され、既に示したもの(送信を
    // 完了したメッセージなど)であるため、残す。
    const latest = Math.max(...messages.map((message) => message.position));
    const newer = (held.get()?.messages ?? []).filter((message) => message.position > latest);
    update({ ...replaced, status: 'open', messages: mergeMessages(messages, newer), hasMore, notice: null });
  }

  return {
    get: held.get,
    open,
    setDraft,
    send,
    setBlockNotice(generation, blockNotice) {
      if (isCurrent(generation)) update({ blockNotice });
    },
    loadOlder,
    receive,
    replace,
    establish(id) {
      if (held.get()?.conversationId === null) adopt(id);
    },
    close() {
      retry = null;
      held.close(null);
    },
  };
}
