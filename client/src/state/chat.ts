// 会話を扱う、状態と手順の口(ADR-0002)。Svelte と、ブラウザの通信の機能に依らない。
//
// 会話の一覧(list.ts)と、開いている会話(conversation.ts)をまとめ、相手の特定(CNV-01)、届いた内容の振り分け(MSG-14)と、
// 復帰の取得(RCN-03)を担う。
// 相手のプロフィールと、プレゼンス(presence.ts)は、相手ごとに、最後に得た1つだけを、ここで持ち、どの箇所にも、それを示す
// (AUTH-44、PRES-05)。
// 1回のログインに、1つ作り、ログイン状態が無効になれば、捨てる(app.ts)。

import { createConversation, type HeldConversation } from './conversation';
import { createList, type HeldList } from './list';
import { createPresences, type ShownPresence } from './presence';
import { createRequests, isCompleted, noticeFor, type Completed, type Notice } from './request';
import { createStore } from './store';
import type {
  ConversationList,
  Delivery,
  History,
  ListedConversation,
  Message,
  MessageDelivery,
  Profile,
  Result,
  Transport,
} from './types';

// ConversationState は、開いている会話について、画面が示すもの。
export type ConversationState = Omit<HeldConversation, 'partnerId'> & { partner: Profile; presence: ShownPresence };

// ListItem は、会話の一覧の1件について、画面が示すもの。presence は、相手のプレゼンスである。
export type ListItem = Omit<ListedConversation, 'partnerPresence'> & { presence: ShownPresence };

// ListState は、会話の一覧について、画面が示すもの。並びは、HeldList の entries と、同じである。
export type ListState = Omit<HeldList, 'entries'> & { conversations: readonly ListItem[] };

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
  // 入力された識別名で、相手を特定して、会話を開く(CNV-01)。応答を待つ間と、完了しなかった場合は、開いている会話を変えない。
  find(): void;
  setDraft(text: string): void;
  send(): void;
  // 過去へ遡る(MSG-15)。
  loadOlder(): void;
  // 届いた内容を扱う(MSG-14、CNV-10、PRES-05)。
  receive(delivery: Delivery): void;
  // 復帰の取得を求め、結果を、示さずに持つ(RCN-03)。別の利用者のものでありうるためである(RCN-06)。すべての応答を得た時に、
  // onSettled を呼ぶ。complete が false は、完了しなかった取得があること(RCN-04)を表し、持った結果は、捨てている。
  // ログイン状態を確かめられないことによる拒否(AUTH-03)では、onLoginRequired を呼び、onSettled を呼ばない。
  // 重ねて呼ぶと、前のものを捨てる。
  prepare(onSettled: (complete: boolean) => void): void;
  // 持っている結果に、替える(RCN-03)。
  commit(): void;
  // 持っている結果と、応答を待っている、復帰の取得を、捨てる。
  cancel(): void;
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

// HeldRecovery は、復帰の取得の、求めた時の状態と、持っている結果。
interface HeldRecovery {
  // generation は、求めた時に開いていた会話の世代。
  generation: number;
  list: Completed<ConversationList> | null;
  // history は、開いていた会話の履歴。id は、その会話の識別子である。会話を開いていない場合と、成立していない会話の相手が、
  // 一覧に見つからなかった場合は、null のままである。
  history: { id: string; outcome: Completed<History> } | null;
}

const initialFind: FindState = { handle: '', finding: false, findNotice: null };

export function createChat({ transport, newSendId, me, onLoginRequired }: ChatDeps): Chat {
  const requests = createRequests(onLoginRequired);
  // profiles は、相手を識別する値ごとの、最後に得たプロフィール(AUTH-44)。
  const profiles = new Map<string, Profile>();
  // presences は、相手のプレゼンス(PRES-05)。一覧にない相手の変化も、持つ。
  const presences = createPresences();
  const list = createList({
    transport,
    ask: requests.ask,
    learn: ({ partner, partnerPresence }) => {
      learn(partner);
      presences.learn(partner.id, partnerPresence);
    },
    onChange: publish,
  });
  const conversation = createConversation({
    transport,
    ask: requests.ask,
    newSendId,
    profileOf,
    onSent: (partnerId, message) => {
      list.reflect(message);
      noteEstablished(partnerId, message);
    },
    onChange: publish,
  });
  // search は、相手の特定の状態。
  let search = initialFind;
  // established は、会話を求める要求の、応答を待つ間に、成立していると分かった、1on1会話の識別子。鍵は、相手を識別する値である。
  let established = new Map<string, string>();
  // recovery は、応答を待っている、または、替えるのを待っている、復帰の取得。
  let recovery: HeldRecovery | null = null;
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
        conversations: entries.map(({ partnerId, ...rest }) => ({
          ...rest,
          partner: profileOf(partnerId),
          presence: presences.of(partnerId),
        })),
      },
      conversation: exposeConversation(conversation.get()),
    };
  }

  function exposeConversation(held: HeldConversation | null): ConversationState | null {
    if (held === null) return null;
    const { partnerId, ...rest } = held;
    // 成立していない会話の相手には、プレゼンスを示さない(PRES-05)。
    const presence = rest.conversationId === null ? null : presences.of(partnerId);
    return { ...rest, partner: profileOf(partnerId), presence };
  }

  function publish(): void {
    state.set(expose());
  }

  function updateFind(patch: Partial<FindState>): void {
    search = { ...search, ...patch };
    publish();
  }

  // partnerIn は、届いたメッセージの会話の、相手を識別する値を返す(MSG-14)。自分の会話でない場合は、null である。
  function partnerIn({ participantIds: [a, b] }: MessageDelivery): string | null {
    if (a === me.id) return b;
    return b === me.id ? a : null;
  }

  // noteEstablished は、会話を求める要求の、応答を待つ間に、届いた内容と、完了した送信から、会話の識別子を覚える。
  function noteEstablished(partnerId: string, { conversationId }: Message): void {
    if (search.finding) established.set(partnerId, conversationId);
  }

  // opened は、会話を開いた回数を返す。
  function opened(): number {
    return conversation.get()?.generation ?? 0;
  }

  function find(): void {
    if (search.finding) return;
    const before = opened();
    established = new Map();
    updateFind({ finding: true, findNotice: null });
    // 識別名は、送る前に検証しない。正は、サーバーである。
    requests.ask(transport.findConversation(search.handle), (outcome) => {
      if (outcome.kind !== 'ok') {
        updateFind({ finding: false, findNotice: noticeFor('find', outcome) });
        return;
      }
      const { partner, conversationId } = outcome.value;
      learn(partner);
      updateFind({ finding: false });
      // 待つ間に、一覧から会話を開いていれば、後に選ばれた、その会話を、示し続ける。
      if (opened() !== before) return;
      // サーバーが会話を引いた後に、成立した会話を、メッセージのない会話として示さないために、待つ間に分かった識別子を見る。
      conversation.open(partner.id, conversationId ?? established.get(partner.id) ?? null);
    });
  }

  function receive(delivery: Delivery): void {
    if (delivery.kind === 'presence') {
      presences.learn(delivery.userId, delivery.presence);
      publish();
      return;
    }
    const { message } = delivery;
    const partnerId = partnerIn(delivery);
    list.reflect(message);
    if (partnerId !== null) noteEstablished(partnerId, message);
    conversation.receive(partnerId, message);
  }

  // establishedIn は、取得した一覧(最初の50件)から、相手との会話を探し、その識別子を返す(RCN-03)。続きは、求めない。
  function establishedIn(outcome: Completed<ConversationList>, partnerId: string): string | undefined {
    if (outcome.kind !== 'ok') return undefined;
    return outcome.value.conversations.find(({ partner }) => partner.id === partnerId)?.conversationId;
  }

  function prepare(onSettled: (complete: boolean) => void): void {
    const target = conversation.get();
    const current: HeldRecovery = { generation: opened(), list: null, history: null };
    recovery = current;
    let waiting = 0;
    let complete = true;

    function request<T>(sent: Promise<Result<T>>, hold: (outcome: Completed<T>) => void): void {
      waiting += 1;
      requests.ask(sent, (outcome) => {
        if (recovery !== current) return;
        waiting -= 1;
        // hold は、続けて求めることがある。
        if (isCompleted(outcome)) hold(outcome);
        else complete = false;
        if (waiting > 0) return;
        if (!complete) recovery = null;
        onSettled(complete);
      });
    }

    function requestHistory(id: string): void {
      request(transport.readHistory(id, null), (outcome) => {
        current.history = { id, outcome };
      });
    }

    request(transport.listConversations(null), (outcome) => {
      current.list = outcome;
      if (target === null || target.conversationId !== null) return;
      // 成立していない会話を開いていた場合は、相手との会話が、成立していないかを、取得した一覧から探す。
      const found = establishedIn(outcome, target.partnerId);
      if (found !== undefined) requestHistory(found);
    });
    if (target !== null && target.conversationId !== null) requestHistory(target.conversationId);
  }

  function commit(): void {
    if (recovery === null) return;
    const { generation, list: listOutcome, history } = recovery;
    recovery = null;
    // 切れている間の変化は、届いていないため、それまでに得たプレゼンスを、すべて捨てる。取得した一覧が、拒否されていた場合も、
    // 同じである(PRES-05)。順を示す値は、サーバーの再起動を越えて、比べられないためでもある(PRES-04)。
    presences.clear();
    if (listOutcome !== null) list.replace(listOutcome);
    // 待つ間に、会話を開いていれば(同じ会話でも)、その会話を、そのまま示す。その履歴は、接続が成り立った後に、求めている。
    if (history !== null && opened() === generation) {
      conversation.replace(history.id, history.outcome);
      return;
    }
    // 求めた後に開いた会話が、成立していない会話であれば(相手の特定の応答が、後から届いた場合)、ここで、取得した一覧から
    // 相手を探す。応答より後、新しい接続の登録より前に保管されたメッセージは、配信では、届かないためである(MSG-19)。
    const target = conversation.get();
    if (listOutcome === null || target === null || target.conversationId !== null) return;
    const found = establishedIn(listOutcome, target.partnerId);
    if (found !== undefined) conversation.establish(found);
  }

  function cancel(): void {
    recovery = null;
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
    setDraft: conversation.setDraft,
    send: conversation.send,
    loadOlder: conversation.loadOlder,
    receive,
    prepare,
    commit,
    cancel,
    close() {
      cancel();
      requests.close();
      list.close();
      conversation.close();
      profiles.clear();
      presences.clear();
      search = initialFind;
      established.clear();
      state.close(expose());
    },
  };
}
