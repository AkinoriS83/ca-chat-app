import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { createChat, type Chat, type ConversationState, type ListItem } from './chat';
import type { ShownPresence } from './presence';
import {
  alice,
  at,
  bob,
  carol,
  CONV,
  delivery,
  FakeTransport,
  last,
  listed,
  message,
  ok,
  OTHER,
  presenceChange,
  rejected,
  sendIds,
  settle,
} from './testing';
import type { ListedConversation, Message, Profile, Result } from './types';

// 会話を扱う、状態と手順のテスト。通信を、偽の実装に替え、時計を進める(ADR-0006「テストの割り当て」)。
// ログインしている利用者は、Alice である。

let transport: FakeTransport;
let chat: Chat;

beforeEach(() => {
  vi.useFakeTimers();
  transport = new FakeTransport();
  chat = createChat({ transport, newSendId: sendIds(), me: alice, onLoginRequired: () => {} });
});

afterEach(() => {
  vi.useRealTimers();
});

function conversation(): ConversationState {
  const current = chat.getState().conversation;
  if (current === null) throw new Error('会話を、開いていない');
  return current;
}

function positions(): number[] {
  return conversation().messages.map((item) => item.position);
}

// 識別名を入力して、相手を特定し、会話を開く。conversationId は、応答が示す、会話の識別子である。
async function find(partner: Profile, conversationId: string | null): Promise<void> {
  chat.setHandle(partner.handle);
  chat.find();
  last(transport.finds).response.reply(ok({ partner, conversationId }));
  await settle();
}

// Bob との、成立していない会話を開いた状態にする。
async function openEmpty(): Promise<void> {
  await find(bob, null);
}

// Bob との、成立している会話を、履歴とともに開いた状態にする。
async function openEstablished(messages: Message[] = [message(1)], hasMore = false): Promise<void> {
  await find(bob, CONV);
  last(transport.histories).response.reply(ok({ messages, hasMore }));
  await settle();
}

// Bob との会話のメッセージが、届く。
function deliver(item: Message): void {
  chat.receive(delivery(item));
}

// Carol との会話のメッセージが、届く。
function deliverFromCarol(position = 1): void {
  chat.receive(delivery(message(position, { conversationId: OTHER, senderId: carol.id }), [carol.id, alice.id]));
}

describe('相手を特定する(CNV-01、CNV-02)', () => {
  it('入力された識別名で、会話を求め、示された相手との会話を開く。識別名の入力は、残る', async () => {
    chat.setHandle('bob');
    chat.find();
    expect(last(transport.finds).handle).toBe('bob');
    expect(chat.getState()).toMatchObject({ finding: true, conversation: null });
    // 応答を待つ間は、重ねて求めない。
    chat.find();
    expect(transport.finds).toHaveLength(1);

    last(transport.finds).response.reply(ok({ partner: bob, conversationId: null }));
    await settle();
    expect(chat.getState()).toMatchObject({ handle: 'bob', finding: false, findNotice: null });
    expect(conversation().partner).toEqual(bob);
  });

  it('識別名を、送る前に検証しない', () => {
    chat.setHandle(' Bob ');
    chat.find();
    expect(last(transport.finds).handle).toBe(' Bob ');
  });

  it('画面の記述として解釈されうる表示名を、そのまま持つ(AUTH-27)', async () => {
    const partner = { ...bob, displayName: '<b>Bob</b>&amp;<img src=x onerror=alert(1)>' };
    await find(partner, null);
    expect(conversation().partner).toEqual(partner);
  });

  it.each([
    [rejected('not_found'), 'partnerNotFound'],
    [rejected('partner_is_self'), 'partnerIsSelf'],
    [rejected('rate_limited'), 'tryLater'],
    [rejected('unreadable'), 'incomplete'],
    [rejected('forbidden'), 'incomplete'],
    [rejected('invalid_input'), 'incomplete'],
    [{ kind: 'failed' } as const, 'incomplete'],
    [{ kind: 'unreachable' } as const, 'incomplete'],
  ])('完了しなかった場合は、理由を示し、前の会話を、入力中の本文とともに、示し続ける。やり直せる(%#)', async (result, notice) => {
    await openEstablished();
    chat.setDraft('入力中の本文');
    const before = conversation();
    chat.find();
    last(transport.finds).response.reply(result);
    await settle();
    expect(chat.getState()).toMatchObject({ finding: false, findNotice: notice });
    expect(conversation()).toEqual(before);

    chat.find();
    expect(chat.getState()).toMatchObject({ finding: true, findNotice: null });
  });

  it('応答は、10秒の直前までは、受け取る(CMN-08)', async () => {
    chat.find();
    await vi.advanceTimersByTimeAsync(9_999);
    expect(chat.getState().finding).toBe(true);
    last(transport.finds).response.reply(ok({ partner: bob, conversationId: null }));
    await settle();
    expect(chat.getState().findNotice).toBeNull();
    expect(conversation().partner).toEqual(bob);
  });

  it('10秒のうちに、応答が届かない場合は、完了できなかったことを示す。後に届いた応答で、表示を変えない(CMN-08)', async () => {
    chat.find();
    await vi.advanceTimersByTimeAsync(10_000);
    expect(chat.getState()).toMatchObject({ finding: false, findNotice: 'incomplete' });
    last(transport.finds).response.reply(ok({ partner: bob, conversationId: CONV }));
    await settle();
    expect(chat.getState()).toMatchObject({ conversation: null, findNotice: 'incomplete' });
  });

  it('応答を待つ間も、開いている会話の、入力、送信、遡ること、届いたメッセージの反映を、止めない', async () => {
    await openEstablished([message(51)], true);
    chat.setHandle('carol');
    chat.find();
    expect(conversation().partner).toEqual(bob);
    deliver(message(52));
    chat.loadOlder();
    last(transport.histories).response.reply(ok({ messages: [message(50)], hasMore: false }));
    chat.setDraft('本文');
    chat.send();
    last(transport.sends).response.reply(ok(message(53, { senderId: alice.id })));
    await settle();
    expect(positions()).toEqual([50, 51, 52, 53]);

    last(transport.finds).response.reply(ok({ partner: carol, conversationId: null }));
    await settle();
    expect(conversation()).toMatchObject({ partner: carol, messages: [], draft: '' });
  });
});

describe('応答を待つ間に、一覧から会話を開いた場合(CNV-01)', () => {
  // 一覧に、Bob と Carol との会話があり、Bob との会話を開いて、Carol を特定する応答を待つ状態にする。
  async function waitWhileListed(): Promise<void> {
    await loadList([listed(carol, 2), listed(bob, 1)]);
    chat.openListed(CONV);
    chat.setHandle('carol');
    chat.find();
  }

  it.each([
    ['別の会話', OTHER, carol],
    ['同じ会話', CONV, bob],
  ])('%s: その会話を示し続け、後に届いた応答では、会話を開かない', async (_label, id, partner) => {
    await waitWhileListed();
    chat.openListed(id);
    chat.setHandle('bob');
    last(transport.histories).response.reply(ok({ messages: [message(1, { conversationId: id })], hasMore: false }));
    await settle();
    chat.setDraft('本文');
    const before = conversation();
    last(transport.finds).response.reply(ok({ partner: { ...carol, id: 'id-dave', handle: 'dave' }, conversationId: null }));
    await settle();
    expect(before.partner).toEqual(partner);
    expect(conversation()).toEqual(before);
    expect(chat.getState()).toMatchObject({ finding: false, findNotice: null });
    expect(transport.histories).toHaveLength(2);
  });

  it('要求が完了しなかった場合は、開いた会話を示し続け、理由を示す', async () => {
    await waitWhileListed();
    chat.openListed(OTHER);
    last(transport.finds).response.reply(rejected('not_found'));
    await settle();
    expect(conversation().partner).toEqual(carol);
    expect(chat.getState()).toMatchObject({ finding: false, findNotice: 'partnerNotFound' });
  });
});

describe('開いている会話を、見分ける値', () => {
  it('世代は、会話を開くたびに(同じ会話でも)変わり、ほかの操作では、変わらない', async () => {
    await openEstablished();
    const first = conversation().generation;
    deliver(message(2));
    chat.setDraft('本文');
    chat.send();
    last(transport.sends).response.reply(ok(message(3, { senderId: alice.id })));
    await settle();
    expect(conversation().generation).toBe(first);

    await find(bob, CONV);
    const second = conversation().generation;
    await loadList([listed(bob, 1)]);
    chat.openListed(CONV);
    expect(new Set([first, second, conversation().generation]).size).toBe(3);
  });

  it('会話の識別子は、成立している会話では、開いた時から、成立していない会話では、成立した時に、入る', async () => {
    await find(carol, OTHER);
    expect(conversation().conversationId).toBe(OTHER);
    await openEmpty();
    expect(conversation().conversationId).toBeNull();
    deliver(message(1));
    expect(conversation().conversationId).toBe(CONV);

    await openEmpty();
    chat.setDraft('最初');
    chat.send();
    last(transport.sends).response.reply(ok(message(1, { senderId: alice.id })));
    await settle();
    expect(conversation().conversationId).toBe(CONV);
  });
});

describe('会話を開く(CNV-01、MSG-15)', () => {
  it('成立していない会話は、メッセージのない会話として示し、履歴を求めない', async () => {
    await openEmpty();
    expect(conversation()).toMatchObject({ status: 'open', partner: bob, messages: [], hasMore: null, notice: null });
    expect(transport.histories).toHaveLength(0);
    expect(transport.finds).toHaveLength(1);
  });

  it('成立している会話は、履歴を求めて、示す', async () => {
    await find(bob, CONV);
    expect(conversation().status).toBe('opening');
    expect(last(transport.histories)).toMatchObject({ conversationId: CONV, before: null });

    last(transport.histories).response.reply(ok({ messages: [message(1), message(2)], hasMore: true }));
    await settle();
    expect(conversation()).toMatchObject({ status: 'open', hasMore: true });
    expect(positions()).toEqual([1, 2]);
    expect(transport.finds).toHaveLength(1);
  });

  it.each([
    [rejected('not_found'), 'conversationNotFound'],
    [{ kind: 'failed' } as const, 'incomplete'],
    [{ kind: 'unreachable' } as const, 'incomplete'],
  ])('履歴の取得が、完了しなかった場合は、理由を示し、開き直せる(%#)', async (result, notice) => {
    await find(bob, CONV);
    last(transport.histories).response.reply(result);
    await settle();
    expect(conversation()).toMatchObject({ status: 'failed', notice, historyLost: false });

    await find(bob, CONV);
    expect(conversation()).toMatchObject({ status: 'opening', notice: null });
    last(transport.histories).response.reply(ok({ messages: [message(1)], hasMore: false }));
    await settle();
    expect(positions()).toEqual([1]);
  });

  it('会話を開き直すと、前の会話についての、要求の結果を捨てる', async () => {
    await find(bob, CONV);
    const first = last(transport.histories);
    await find(carol, null);

    first.response.reply(ok({ messages: [message(1)], hasMore: false }));
    await settle();
    expect(conversation()).toMatchObject({ status: 'open', partner: carol, messages: [], hasMore: null });
  });
});

describe('届いたメッセージ(MSG-14、MSG-19)', () => {
  it('開いている会話のメッセージを示し、開いていない会話のメッセージは、示さない', async () => {
    await openEstablished([message(1)]);
    deliver(message(2));
    deliverFromCarol(7);
    expect(positions()).toEqual([1, 2]);
  });

  it('会話を開いていない間に届いたメッセージは、会話を開かず、会話と履歴を求めない', () => {
    deliver(message(1));
    expect(chat.getState()).toMatchObject({ conversation: null });
    expect(transport.finds).toHaveLength(0);
    expect(transport.histories).toHaveLength(0);
  });

  it.each([
    ['相手', bob.id, [alice.id, bob.id]],
    ['自分', alice.id, [bob.id, alice.id]],
  ] as const)(
    '成立していない会話に、%sが送った、最初のメッセージが届くと、会話を求めずに、示す',
    async (_label, senderId, participantIds) => {
      await openEmpty();
      const first = message(1, { senderId });
      chat.receive(delivery(first, participantIds));
      expect(conversation().messages).toEqual([first]);
      expect(last(transport.histories)).toMatchObject({ conversationId: CONV, before: null });

      last(transport.histories).response.reply(ok({ messages: [first], hasMore: false }));
      await settle();
      expect(conversation()).toMatchObject({ status: 'open', hasMore: false, historyLost: false, messages: [first] });
      expect(transport.finds).toHaveLength(1);
    },
  );

  it('成立していない会話を開いている間に、ほかの会話のメッセージが届いても、示さず、何も求めない', async () => {
    await openEmpty();
    deliverFromCarol();
    // 相手が、第三者と行う会話。届くことは、ないが、参加者の2人ともを、見る。
    chat.receive(delivery(message(1, { conversationId: 'conv-bob-carol' }), [bob.id, carol.id]));
    expect(conversation()).toMatchObject({ status: 'open', messages: [], historyLost: false });
    expect(transport.finds).toHaveLength(1);
    expect(transport.histories).toHaveLength(0);
  });

  it('相手を特定する応答を待つ間に、その相手との、最初のメッセージが届いた場合は、開いた会話が、履歴を示す', async () => {
    chat.setHandle('bob');
    chat.find();
    deliverFromCarol();
    deliver(message(1));
    // 応答は、サーバーが、メッセージの保管より前に引いた、成立していない状態を示す。
    last(transport.finds).response.reply(ok({ partner: bob, conversationId: null }));
    await settle();

    expect(last(transport.histories)).toMatchObject({ conversationId: CONV, before: null });
    last(transport.histories).response.reply(ok({ messages: [message(1)], hasMore: false }));
    await settle();
    expect(positions()).toEqual([1]);
    expect(transport.finds).toHaveLength(1);
  });

  it('相手を特定する応答を待つ間に、その相手への、最初の送信が完了した場合も、同じである', async () => {
    await openEmpty();
    chat.setDraft('最初');
    chat.send();
    chat.find();
    last(transport.sends).response.reply(ok(message(1, { senderId: alice.id, body: '最初' })));
    await settle();
    const asked = transport.histories.length;
    last(transport.finds).response.reply(ok({ partner: bob, conversationId: null }));
    await settle();
    expect(conversation()).toMatchObject({ status: 'opening', conversationId: CONV });
    expect(transport.histories).toHaveLength(asked + 1);
  });

  it('待つ間に、ほかの会話のメッセージだけが届いた場合は、成立していない会話として示す。控えは、次に、持ち越さない', async () => {
    chat.find();
    deliverFromCarol();
    last(transport.finds).response.reply(ok({ partner: bob, conversationId: null }));
    await settle();
    expect(conversation()).toMatchObject({ status: 'open', partner: bob });

    await find(carol, null);
    expect(conversation()).toMatchObject({ status: 'open', partner: carol });
    expect(transport.histories).toHaveLength(0);
  });

  it('履歴の応答を待つ間に届いたメッセージを、欠かさない', async () => {
    await find(bob, CONV);

    // 履歴の応答は、このメッセージが保管される前の姿である。
    deliver(message(3));
    last(transport.histories).response.reply(ok({ messages: [message(1), message(2)], hasMore: false }));
    await settle();
    expect(positions()).toEqual([1, 2, 3]);
  });

  it('届いた順に依らず、順序で並べ、同じメッセージを、1回だけ示す(MSG-18)', async () => {
    await openEstablished([message(2)]);
    deliver(message(5));
    deliver(message(3));
    deliver(message(5));
    deliver(message(4));
    deliver(message(2));
    expect(positions()).toEqual([2, 3, 4, 5]);
  });

  it.each([
    ['拒否', rejected('not_found')],
    ['失敗', { kind: 'failed' } as const],
    ['到達できない', { kind: 'unreachable' } as const],
  ])('識別子が分かった時の、履歴の取得が、完了しなかった場合(%s)は、取得できなかったことを示す', async (_label, result) => {
    await openEmpty();
    deliver(message(2));
    last(transport.histories).response.reply(result);
    await settle();
    expect(conversation()).toMatchObject({ status: 'open', historyLost: true, notice: null, sendNotice: null });

    // 以後に届いた、その会話のメッセージは、示す。表示は、会話を開き直すまで、保つ。
    deliver(message(3));
    expect(positions()).toEqual([2, 3]);
    expect(conversation().historyLost).toBe(true);

    // 開き直すと、履歴を求め直す。
    await find(bob, CONV);
    expect(conversation()).toMatchObject({ status: 'opening', historyLost: false });
    expect(last(transport.histories)).toMatchObject({ conversationId: CONV, before: null });
  });

  it('その履歴の応答が、10秒のうちに届かない場合も、取得できなかったことを示す(CMN-08)', async () => {
    await openEmpty();
    deliver(message(1));
    await vi.advanceTimersByTimeAsync(10_000);
    expect(conversation()).toMatchObject({ status: 'open', historyLost: true });
    expect(positions()).toEqual([1]);
  });
});

describe('送信(MSG-05、MSG-07、MSG-08)', () => {
  it('会話の識別子が、分かっていれば、会話を指定する形で送り、完了したメッセージを示して、入力欄を空にする', async () => {
    await openEstablished([message(1)]);
    chat.setDraft('こんにちは');
    chat.send();
    expect(last(transport.sends)).toMatchObject({
      target: { conversationId: CONV },
      sendId: 'send-1',
      body: 'こんにちは',
    });
    // 完了を示されるまでは、メッセージを示さない。
    expect(conversation()).toMatchObject({ sending: true, draft: 'こんにちは' });
    expect(positions()).toEqual([1]);

    last(transport.sends).response.reply(ok(message(2, { senderId: alice.id, body: 'こんにちは' })));
    await settle();
    expect(conversation()).toMatchObject({ sending: false, draft: '', sendNotice: null });
    expect(positions()).toEqual([1, 2]);
  });

  it('会話の識別子が、分かっていなければ、相手を指定する形で送り、完了で分かった識別子を採って、履歴を求める', async () => {
    await openEmpty();
    chat.setDraft('最初');
    chat.send();
    expect(last(transport.sends).target).toEqual({ partner: 'bob', partnerId: bob.id });

    last(transport.sends).response.reply(ok(message(1, { senderId: alice.id, body: '最初' })));
    await settle();
    expect(positions()).toEqual([1]);
    expect(conversation().draft).toBe('');
    expect(last(transport.histories)).toMatchObject({ conversationId: CONV, before: null });

    // 行き違いで、相手のメッセージが、先に保管されていた場合も、履歴で示す。
    last(transport.histories).response.reply(
      ok({ messages: [message(1, { senderId: alice.id, body: '最初' })], hasMore: false }),
    );
    await settle();
    expect(positions()).toEqual([1]);
    expect(conversation()).toMatchObject({ hasMore: false, historyLost: false });

    // 以後は、会話を指定する形で送る。
    chat.setDraft('次');
    chat.send();
    expect(last(transport.sends).target).toEqual({ conversationId: CONV });
  });

  it('相手を指定した送信の完了の後の、履歴の取得が、完了しなかった場合は、取得できなかったことを示す', async () => {
    await openEmpty();
    chat.setDraft('最初');
    chat.send();
    last(transport.sends).response.reply(ok(message(2, { senderId: alice.id, body: '最初' })));
    await settle();
    last(transport.histories).response.reply(rejected('not_found'));
    await settle();
    expect(conversation()).toMatchObject({ status: 'open', historyLost: true, notice: null, sendNotice: null });
    expect(positions()).toEqual([2]);
  });

  it('完了と配信の、どちらが先でも、1回だけ示す(MSG-19)', async () => {
    await openEstablished([message(1)]);
    const sent = message(2, { senderId: alice.id, body: 'A' });

    // 配信が、先に届く。届いた時点で、示す。
    chat.setDraft('A');
    chat.send();
    deliver(sent);
    await settle();
    expect(positions()).toEqual([1, 2]);
    last(transport.sends).response.reply(ok(sent));
    await settle();
    expect(positions()).toEqual([1, 2]);

    // 完了が、先に届く。
    const next = message(3, { senderId: alice.id, body: 'B' });
    chat.setDraft('B');
    chat.send();
    last(transport.sends).response.reply(ok(next));
    await settle();
    deliver(next);
    await settle();
    expect(positions()).toEqual([1, 2, 3]);
  });

  it('応答を待つ間は、次の送信と、本文の書き換えを、受け付けない', async () => {
    await openEstablished();
    chat.setDraft('A');
    chat.send();
    chat.send();
    chat.setDraft('B');
    expect(transport.sends).toHaveLength(1);
    expect(conversation().draft).toBe('A');

    last(transport.sends).response.reply({ kind: 'failed' });
    await settle();
    chat.send();
    expect(transport.sends).toHaveLength(2);
  });

  it('本文を、送る前に検証しない', async () => {
    await openEstablished();
    chat.send();
    expect(last(transport.sends).body).toBe('');
  });

  it.each([
    ['body_invalid_char', 'bodyInvalidChar'],
    ['body_too_long', 'bodyTooLong'],
    ['body_empty', 'bodyEmpty'],
    ['invalid_input', 'sendRejected'],
    ['partner_is_self', 'partnerIsSelf'],
    ['not_found', 'conversationNotFound'],
    ['rate_limited', 'tryLater'],
    ['unreadable', 'incomplete'],
    ['forbidden', 'incomplete'],
    ['定めのない符号', 'incomplete'],
  ])('送信が、%s で拒否された場合は、%s を示し、入力された本文を保つ', async (code, notice) => {
    await openEstablished();
    chat.setDraft('本文');
    chat.send();
    last(transport.sends).response.reply(rejected(code));
    await settle();
    expect(conversation()).toMatchObject({ sending: false, draft: '本文', sendNotice: notice, notice: null });
    expect(positions()).toEqual([1]);
  });

  it('相手を指定する送信が、頻度の上限で拒否された場合も、しばらく待つことを示し、本文を保つ。会話は、成立していないままである(MSG-21)', async () => {
    await openEmpty();
    chat.setDraft('本文');
    chat.send();
    expect(last(transport.sends).target).toEqual({ partner: bob.handle, partnerId: bob.id });
    last(transport.sends).response.reply(rejected('rate_limited'));
    await settle();
    expect(conversation()).toMatchObject({ sending: false, draft: '本文', sendNotice: 'tryLater', messages: [] });
    expect(transport.histories).toHaveLength(0);
  });

  it('完了しなかった送信を、本文を変えずに送り直すときは、同じ送信の識別子を添える(CMN-07、CMN-09)', async () => {
    await openEstablished();
    chat.setDraft('本文');
    chat.send();
    last(transport.sends).response.reply({ kind: 'failed' });
    await settle();
    expect(conversation()).toMatchObject({ draft: '本文', sendNotice: 'incomplete' });

    chat.send();
    expect(conversation().sendNotice).toBeNull();
    expect(last(transport.sends)).toMatchObject({ sendId: 'send-1', body: '本文' });
    last(transport.sends).response.reply({ kind: 'unreachable' });
    await settle();
    expect(conversation()).toMatchObject({ draft: '本文', sendNotice: 'incomplete' });

    chat.send();
    expect(last(transport.sends).sendId).toBe('send-1');
    last(transport.sends).response.reply(ok(message(2, { senderId: alice.id, body: '本文' })));
    await settle();
    expect(positions()).toEqual([1, 2]);

    // 完了した後は、同じ本文でも、新しい送信である。
    chat.setDraft('本文');
    chat.send();
    expect(last(transport.sends).sendId).toBe('send-2');
  });

  it('本文を変えて送り直すときは、新しい送信の識別子を添える', async () => {
    await openEstablished();
    chat.setDraft('本文');
    chat.send();
    last(transport.sends).response.reply({ kind: 'failed' });
    await settle();

    chat.setDraft('本文を変えた');
    chat.send();
    expect(last(transport.sends)).toMatchObject({ sendId: 'send-2', body: '本文を変えた' });
  });

  it('10秒のうちに、応答が届かない場合は、完了できなかったことを示す。後に届いた応答で、表示を変えない(CMN-08)', async () => {
    await openEstablished();
    chat.setDraft('本文');
    chat.send();
    await vi.advanceTimersByTimeAsync(9_999);
    expect(conversation()).toMatchObject({ sending: true, sendNotice: null });
    await vi.advanceTimersByTimeAsync(1);
    expect(conversation()).toMatchObject({ sending: false, draft: '本文', sendNotice: 'incomplete' });

    const sent = message(2, { senderId: alice.id, body: '本文' });
    last(transport.sends).response.reply(ok(sent));
    await settle();
    expect(conversation()).toMatchObject({ draft: '本文', sendNotice: 'incomplete' });
    expect(positions()).toEqual([1]);

    // 保管されていたメッセージは、届けば、示す。その場合も、表示と、入力された本文を、保つ(MSG-08)。
    deliver(sent);
    await settle();
    expect(positions()).toEqual([1, 2]);
    expect(conversation()).toMatchObject({ draft: '本文', sendNotice: 'incomplete' });

    // 送り直しは、同じ送信の識別子で行う。
    chat.send();
    expect(last(transport.sends).sendId).toBe('send-1');
    last(transport.sends).response.reply(ok(sent));
    await settle();
    expect(positions()).toEqual([1, 2]);
    expect(conversation()).toMatchObject({ draft: '', sendNotice: null });
  });

  it('会話を開くと、入力欄を空にし、送り直しのための、送信の識別子を捨てる', async () => {
    await openEstablished();
    chat.setDraft('本文');
    chat.send();
    last(transport.sends).response.reply({ kind: 'failed' });
    await settle();

    chat.find();
    // 会話を開くまでは、保つ。
    expect(conversation()).toMatchObject({ draft: '本文', sendNotice: 'incomplete' });
    last(transport.finds).response.reply(ok({ partner: carol, conversationId: null }));
    await settle();
    expect(conversation()).toMatchObject({ draft: '', sendNotice: null });
    chat.setDraft('本文');
    chat.send();
    expect(last(transport.sends)).toMatchObject({ target: { partner: 'carol', partnerId: carol.id }, sendId: 'send-2' });
  });

  // 別の会話を開いた場合と、同じ会話を開き直した場合。
  it.each([
    ['完了', carol, null, ok(message(2, { senderId: alice.id, body: '本文' }))],
    ['完了しなかった', carol, null, { kind: 'failed' } as const],
    ['完了しなかった', bob, CONV, { kind: 'failed' } as const],
  ])(
    '応答を待つ間に、会話を開くと、本文は残らず、前の送信の結果(%s)を示さない(%#)',
    async (_label, partner, id, result) => {
      await openEstablished();
      chat.setDraft('本文');
      chat.send();

      await find(partner, id);
      const opened = conversation();
      expect(opened).toMatchObject({ partner, messages: [], draft: '', sending: false, sendNotice: null });
      last(transport.sends).response.reply(result);
      await settle();
      expect(conversation()).toEqual(opened);
    },
  );
});

describe('過去へ遡る(MSG-15、MSG-17)', () => {
  it('示しているうちの、最も古いメッセージの順序を、起点として、続きを求める', async () => {
    await openEstablished([message(51), message(52)], true);
    chat.loadOlder();
    expect(conversation().loadingOlder).toBe(true);
    expect(last(transport.histories)).toMatchObject({ conversationId: CONV, before: 51 });
    // 応答を待つ間は、重ねて求めない。
    chat.loadOlder();
    expect(transport.histories).toHaveLength(2);

    last(transport.histories).response.reply(ok({ messages: [message(49), message(50)], hasMore: true }));
    await settle();
    expect(positions()).toEqual([49, 50, 51, 52]);
    expect(conversation()).toMatchObject({ loadingOlder: false, hasMore: true });

    chat.loadOlder();
    expect(last(transport.histories).before).toBe(49);
    last(transport.histories).response.reply(ok({ messages: [message(48)], hasMore: false }));
    await settle();
    expect(positions()).toEqual([48, 49, 50, 51, 52]);
    expect(conversation().hasMore).toBe(false);

    // 残っていなければ、求めない。
    chat.loadOlder();
    expect(transport.histories).toHaveLength(3);
  });

  it.each([
    [rejected('invalid_input'), 'historyRejected'],
    [rejected('not_found'), 'conversationNotFound'],
    [{ kind: 'failed' } as const, 'incomplete'],
  ])('続きを求める要求が、完了しなかった場合は、理由を示し、やり直せる(%#)', async (result, notice) => {
    await openEstablished([message(51)], true);
    chat.loadOlder();
    last(transport.histories).response.reply(result);
    await settle();
    expect(conversation()).toMatchObject({ loadingOlder: false, notice, hasMore: true, historyLost: false });
    expect(positions()).toEqual([51]);

    chat.loadOlder();
    expect(conversation().notice).toBeNull();
    last(transport.histories).response.reply(ok({ messages: [message(50)], hasMore: false }));
    await settle();
    expect(positions()).toEqual([50, 51]);
  });

  it('10秒のうちに、応答が届かない場合は、完了できなかったことを示す(CMN-08)', async () => {
    await openEstablished([message(51)], true);
    chat.loadOlder();
    await vi.advanceTimersByTimeAsync(10_000);
    expect(conversation()).toMatchObject({ loadingOlder: false, notice: 'incomplete' });

    last(transport.histories).response.reply(ok({ messages: [message(50)], hasMore: false }));
    await settle();
    expect(positions()).toEqual([51]);
    expect(conversation()).toMatchObject({ notice: 'incomplete', hasMore: true });
  });

  it('成立していない会話では、求めない', async () => {
    await openEmpty();
    chat.loadOlder();
    expect(transport.histories).toHaveLength(0);
  });
});

// 一覧に示される、会話の識別子。
function listedIds(): string[] {
  return chat.getState().list.conversations.map((item) => item.conversationId);
}

// 一覧に示される1件。listed の、画面に示す形である。
function row(partner: Profile, n: number, presence: ShownPresence = 'offline'): ListItem {
  return { conversationId: `conv-alice-${partner.handle}`, partner, presence, lastSentAt: at(n) };
}

// 一覧の、最初の取得が、完了した状態にする。
async function loadList(conversations: ListedConversation[], next: string | null = null): Promise<void> {
  chat.loadList();
  last(transport.lists).response.reply(ok({ conversations, next }));
  await settle();
}

// partner との会話の、日時 n のメッセージが、届く。
function arrive(partner: Profile, n: number): void {
  const item = message(n, { conversationId: `conv-alice-${partner.handle}`, senderId: partner.id, sentAt: at(n) });
  chat.receive(delivery(item, [alice.id, partner.id]));
}

const dave: Profile = { id: 'id-dave', handle: 'dave', displayName: 'Dave' };
const DAVE = 'conv-alice-dave';

// 取得が、完了しない場合。応答を待つ時間は、別に確かめる。
const incompletes: [string, Result<never>][] = [
  ['失敗', { kind: 'failed' }],
  ['到達できない', { kind: 'unreachable' }],
  ['拒否', rejected('not_found')],
  ['入力の拒否', rejected('invalid_input')],
];

describe('会話の一覧の取得(CNV-08)', () => {
  it('応答の並びで示す。応答を待つ間は、重ねて求めない', async () => {
    expect(chat.getState().list).toEqual({ conversations: [], loading: false, hasMore: null, failed: false });
    chat.loadList();
    chat.loadList();
    expect(transport.lists).toHaveLength(1);
    expect(last(transport.lists).after).toBeNull();
    expect(chat.getState().list).toMatchObject({ loading: true, hasMore: null });

    last(transport.lists).response.reply(ok({ conversations: [listed(carol, 2), listed(bob, 1)], next: null }));
    await settle();
    const conversations = [row(carol, 2), row(bob, 1)];
    expect(chat.getState().list).toEqual({ conversations, loading: false, hasMore: false, failed: false });
  });

  it('会話がない場合は、0件と、残っていないことを示す', async () => {
    await loadList([]);
    expect(chat.getState().list).toEqual({ conversations: [], loading: false, hasMore: false, failed: false });
  });

  it('続きは、応答が添えた値を、そのまま指定して求め、取得済みの会話に合わせる', async () => {
    await loadList([listed(bob, 3)], '3_値');
    expect(chat.getState().list.hasMore).toBe(true);
    chat.loadMoreList();
    chat.loadMoreList();
    expect(transport.lists).toHaveLength(2);
    expect(last(transport.lists).after).toBe('3_値');
    last(transport.lists).response.reply(ok({ conversations: [listed(carol, 2)], next: '2_値' }));
    await settle();
    expect(listedIds()).toEqual([CONV, OTHER]);

    chat.loadMoreList();
    expect(last(transport.lists).after).toBe('2_値');
    // 既にある会話が、重ねて示されても、1回だけ示す。
    last(transport.lists).response.reply(ok({ conversations: [listed(carol, 2), listed(dave, 1)], next: null }));
    await settle();
    expect(listedIds()).toEqual([CONV, OTHER, DAVE]);
    expect(chat.getState().list.hasMore).toBe(false);

    // 残っていなければ、求めない。
    chat.loadMoreList();
    expect(transport.lists).toHaveLength(3);
  });
});

describe('一覧の会話を開く(CNV-09)', () => {
  it('履歴を求めて、示す。会話を求めず、入力された識別名を、変えない', async () => {
    await loadList([listed(carol, 2), listed(bob, 1)]);
    await find(carol, OTHER);
    chat.openListed(CONV);
    expect(conversation()).toMatchObject({ status: 'opening', partner: bob });
    expect(last(transport.histories)).toMatchObject({ conversationId: CONV, before: null });
    last(transport.histories).response.reply(ok({ messages: [message(1)], hasMore: false }));
    await settle();
    expect(positions()).toEqual([1]);
    expect(transport.finds).toHaveLength(1);
    expect(chat.getState()).toMatchObject({ handle: 'carol' });

    // 送信は、会話を指定する形になる。
    chat.setDraft('本文');
    chat.send();
    expect(last(transport.sends).target).toEqual({ conversationId: CONV });
  });

  it('一覧にない会話は、開かない', async () => {
    await loadList([listed(bob, 1)]);
    chat.openListed(OTHER);
    expect(chat.getState().conversation).toBeNull();
    expect(transport.histories).toHaveLength(0);
  });
});

describe('一覧への、即時の反映(CNV-10、CNV-13、MSG-14)', () => {
  it('届いたメッセージで、一覧にある会話を移し、開いている会話の中には、示さない。何も求めない', async () => {
    await loadList([listed(carol, 2), listed(bob, 1)]);
    chat.openListed(OTHER);
    last(transport.histories).response.reply(ok({ messages: [], hasMore: false }));
    await settle();
    arrive(bob, 3);
    expect(chat.getState().list.conversations).toEqual([row(bob, 3), row(carol, 2)]);
    expect(positions()).toEqual([]);

    // 開いている会話も、移す。
    arrive(carol, 4);
    expect(listedIds()).toEqual([OTHER, CONV]);
    expect(positions()).toEqual([4]);
    expect(transport.listed).toHaveLength(0);
    expect(transport.finds).toHaveLength(0);
  });

  it('送信の日時に当たる位置へ移す。より新しいメッセージを、反映している会話は、移さない', async () => {
    await loadList([listed(carol, 5), listed(dave, 3), listed(bob, 1)]);
    arrive(bob, 4);
    expect(listedIds()).toEqual([OTHER, CONV, DAVE]);
    arrive(carol, 2);
    expect(chat.getState().list.conversations).toEqual([row(carol, 5), row(bob, 4), row(dave, 3)]);
  });

  it('送信の完了で、移す。応答を待つ間に、別の会話を開いた場合も、同じである', async () => {
    await loadList([listed(carol, 2), listed(bob, 1)]);
    chat.openListed(CONV);
    last(transport.histories).response.reply(ok({ messages: [], hasMore: false }));
    await settle();
    chat.setDraft('本文');
    chat.send();
    chat.openListed(OTHER);
    last(transport.sends).response.reply(ok(message(1, { senderId: alice.id, sentAt: at(3) })));
    await settle();
    expect(chat.getState().list.conversations).toEqual([row(bob, 3), row(carol, 2)]);
    expect(conversation()).toMatchObject({ partner: carol, messages: [] });
  });

  it('最初のメッセージの送信の完了で、1件分を求めて、加える。配信も届いた場合に、重ねて求めない', async () => {
    await loadList([listed(carol, 2)]);
    await openEmpty();
    chat.setDraft('最初');
    chat.send();
    const sent = message(1, { senderId: alice.id, sentAt: at(3) });
    last(transport.sends).response.reply(ok(sent));
    await settle();
    deliver(sent);
    expect(transport.listed).toHaveLength(1);
    expect(last(transport.listed).conversationId).toBe(CONV);
    // 相手のプロフィールが分かっていても、応答までは、加えない。
    expect(listedIds()).toEqual([OTHER]);
    last(transport.listed).response.reply(ok(listed(bob, 3)));
    await settle();
    expect(listedIds()).toEqual([CONV, OTHER]);
  });

  it('1件分は、応答を待つ間、重ねて求めず、その間に届いた、より新しいメッセージの位置に加える', async () => {
    await loadList([listed(carol, 3)]);
    arrive(bob, 2);
    arrive(bob, 4);
    arrive(bob, 1);
    expect(transport.listed).toHaveLength(1);
    // 応答は、後のメッセージが保管される前の姿である。
    last(transport.listed).response.reply(ok(listed(bob, 2)));
    await settle();
    expect(chat.getState().list.conversations).toEqual([row(bob, 4), row(carol, 3)]);

    // 加わった後は、求めない。
    arrive(bob, 5);
    expect(transport.listed).toHaveLength(1);
  });

  it('続きにある会話が、1件分で先に加わっても、続きの取得の後に、1回だけ示す', async () => {
    await loadList([listed(carol, 3)], 'next-1');
    arrive(bob, 4);
    last(transport.listed).response.reply(ok(listed(bob, 4)));
    await settle();
    chat.loadMoreList();
    last(transport.lists).response.reply(ok({ conversations: [listed(bob, 1), listed(dave, 0)], next: null }));
    await settle();
    expect(chat.getState().list.conversations).toEqual([row(bob, 4), row(carol, 3), row(dave, 0)]);
  });

  it.each(['一覧', '1件分'])('一覧の応答を待つ間に届いた会話を、1回だけ、新しい日時で示す(%s の応答が先)', async (first) => {
    chat.loadList();
    arrive(bob, 4);
    // 一覧の応答は、届いたメッセージが保管される前の姿である。
    const page = ok({ conversations: [listed(carol, 3), listed(bob, 1)], next: null });
    if (first === '一覧') last(transport.lists).response.reply(page);
    else last(transport.listed).response.reply(ok(listed(bob, 4)));
    await settle();
    expect(listedIds()[0]).toBe(CONV);

    if (first === '一覧') last(transport.listed).response.reply(ok(listed(bob, 4)));
    else last(transport.lists).response.reply(page);
    await settle();
    expect(chat.getState().list).toEqual({
      conversations: [row(bob, 4), row(carol, 3)],
      loading: false,
      hasMore: false,
      failed: false,
    });
  });
});

describe('一覧を取得できなかった場合(CNV-12)', () => {
  it.each(incompletes)('最初の取得が、完了しなかった場合(%s)は、そのことを示し、やり直せる。相手の特定を、妨げない', async (_label, result) => {
    chat.loadList();
    last(transport.lists).response.reply(result);
    await settle();
    expect(chat.getState().list).toEqual({ conversations: [], loading: false, hasMore: null, failed: true });

    await openEstablished();
    expect(positions()).toEqual([1]);

    chat.retryList();
    chat.retryList();
    expect(transport.lists).toHaveLength(2);
    expect(last(transport.lists).after).toBeNull();
    // 完了するまでは、表示を保つ。
    expect(chat.getState().list).toMatchObject({ loading: true, failed: true });
    last(transport.lists).response.reply(ok({ conversations: [listed(bob, 1)], next: null }));
    await settle();
    expect(chat.getState().list).toMatchObject({ hasMore: false, failed: false });
    expect(listedIds()).toEqual([CONV]);
  });

  it.each([
    ['やり直す操作', () => chat.retryList()],
    ['続きを求める操作', () => chat.loadMoreList()],
  ])('続きの取得が、完了しなかった場合は、取得済みの会話を保ち、%sで、同じ続きを求め直す', async (_label, again) => {
    await loadList([listed(bob, 3)], 'next-1');
    chat.loadMoreList();
    last(transport.lists).response.reply({ kind: 'failed' });
    await settle();
    expect(chat.getState().list).toMatchObject({ loading: false, hasMore: true, failed: true });
    expect(listedIds()).toEqual([CONV]);

    again();
    expect(last(transport.lists).after).toBe('next-1');
    last(transport.lists).response.reply(ok({ conversations: [listed(carol, 2)], next: 'next-2' }));
    await settle();
    expect(chat.getState().list).toMatchObject({ hasMore: true, failed: false });

    // 完了した後は、やり直すものが、ない。続きは、次の位置から求める。
    chat.retryList();
    expect(transport.lists).toHaveLength(3);
    chat.loadMoreList();
    expect(last(transport.lists).after).toBe('next-2');
  });

  it.each(incompletes)('1件分の取得が、完了しなかった場合(%s)は、その会話を加えず、やり直しで、同じ1件分を求め直す', async (_label, result) => {
    await loadList([listed(carol, 1)]);
    arrive(bob, 3);
    last(transport.listed).response.reply(result);
    await settle();
    expect(chat.getState().list).toMatchObject({ hasMore: false, failed: true });
    expect(listedIds()).toEqual([OTHER]);

    chat.retryList();
    chat.retryList();
    expect(transport.listed).toHaveLength(2);
    expect(last(transport.listed).conversationId).toBe(CONV);
    expect(transport.lists).toHaveLength(1);
    last(transport.listed).response.reply(ok(listed(bob, 3)));
    await settle();
    expect(chat.getState().list.failed).toBe(false);
    expect(listedIds()).toEqual([CONV, OTHER]);
  });

  it('1件分の取得が、完了しなかった会話に、次のメッセージが届くと、求め直し、完了すると、表示を除く', async () => {
    await loadList([listed(carol, 1)]);
    arrive(bob, 3);
    last(transport.listed).response.reply({ kind: 'failed' });
    await settle();
    arrive(bob, 4);
    expect(transport.listed).toHaveLength(2);
    last(transport.listed).response.reply(ok(listed(bob, 4)));
    await settle();
    expect(chat.getState().list).toMatchObject({ conversations: [row(bob, 4), row(carol, 1)], failed: false });
  });

  it('1件分の取得が、完了しなかった会話を、一覧の応答が示すと、届いた日時で加え、表示を除く', async () => {
    chat.loadList();
    arrive(bob, 3);
    last(transport.listed).response.reply({ kind: 'failed' });
    await settle();
    expect(chat.getState().list.failed).toBe(true);

    // 一覧の応答は、届いたメッセージが保管される前の姿である。
    last(transport.lists).response.reply(ok({ conversations: [listed(carol, 2), listed(bob, 1)], next: null }));
    await settle();
    expect(chat.getState().list).toMatchObject({ conversations: [row(bob, 3), row(carol, 2)], failed: false });

    // やり直すものは、ない。
    chat.retryList();
    expect(transport.listed).toHaveLength(1);
  });

  it('完了しなかった取得を、すべて求め直し、すべてが完了するまで、表示を保つ', async () => {
    chat.loadList();
    arrive(bob, 3);
    arrive(carol, 2);
    last(transport.lists).response.reply({ kind: 'failed' });
    for (const one of transport.listed) one.response.reply({ kind: 'unreachable' });
    await settle();

    chat.retryList();
    expect(transport.lists).toHaveLength(2);
    expect(transport.listed.map((one) => one.conversationId)).toEqual([CONV, OTHER, CONV, OTHER]);
    // 一覧の応答が、届いたメッセージより前の姿でも、届いた日時で並べる。
    last(transport.lists).response.reply(ok({ conversations: [listed(carol, 1)], next: null }));
    transport.listed[2]?.response.reply(ok(listed(bob, 3)));
    await settle();
    expect(chat.getState().list).toMatchObject({ conversations: [row(bob, 3), row(carol, 2)], failed: true });

    last(transport.listed).response.reply(ok(listed(carol, 2)));
    await settle();
    expect(chat.getState().list.failed).toBe(false);
  });

  it('10秒のうちに、応答が届かない場合も、同じである。後に届いた応答で、表示を変えない(CMN-08)', async () => {
    chat.loadList();
    arrive(bob, 1);
    await vi.advanceTimersByTimeAsync(9_999);
    expect(chat.getState().list).toMatchObject({ loading: true, failed: false });
    await vi.advanceTimersByTimeAsync(1);
    last(transport.lists).response.reply(ok({ conversations: [listed(carol, 2)], next: null }));
    last(transport.listed).response.reply(ok(listed(bob, 1)));
    await settle();
    expect(chat.getState().list).toEqual({ conversations: [], loading: false, hasMore: null, failed: true });

    chat.retryList();
    expect(transport.lists).toHaveLength(2);
    expect(transport.listed).toHaveLength(2);
  });
});

describe('相手のプロフィール(AUTH-44)', () => {
  const renamed: Profile = { ...bob, handle: 'bob2', displayName: '新しい Bob' };

  // 一覧と、開いている会話の相手。
  function shown(): (Profile | undefined)[] {
    const { list, conversation: open } = chat.getState();
    return [list.conversations.find((item) => item.conversationId === CONV)?.partner, open?.partner];
  }

  it('相手を特定すると、一覧と、開いている会話にも、その値で示す', async () => {
    await loadList([listed(bob, 1)]);
    await find(renamed, CONV);
    expect(shown()).toEqual([renamed, renamed]);
  });

  it('待つ間に、一覧から会話を開いたために、会話を開かなかった応答の値も、反映する', async () => {
    await loadList([listed(bob, 1)]);
    chat.find();
    chat.openListed(CONV);
    last(transport.finds).response.reply(ok({ partner: renamed, conversationId: CONV }));
    await settle();
    expect(shown()).toEqual([renamed, renamed]);
  });

  it('一覧の応答が示した値を、開いている会話にも、示す', async () => {
    await openEstablished();
    await loadList([{ ...listed(bob, 1), partner: renamed }]);
    expect(shown()).toEqual([renamed, renamed]);
  });

  it('1件分の応答が示した値を、開いている会話にも、示す', async () => {
    await openEstablished();
    arrive(bob, 2);
    last(transport.listed).response.reply(ok({ ...listed(bob, 2), partner: renamed }));
    await settle();
    expect(shown()).toEqual([renamed, renamed]);
  });

  it('後に求めた方でなく、後に届いた方の値で示す', async () => {
    chat.loadList();
    await find(renamed, CONV);
    last(transport.lists).response.reply(ok({ conversations: [listed(bob, 1)], next: null }));
    await settle();
    expect(shown()).toEqual([bob, bob]);
  });
});

// Bob のプレゼンス。一覧と、開いている会話に、示されるもの。どちらかに、Bob との会話がない場合は、undefined である。
function shownPresences(): (ShownPresence | undefined)[] {
  const { list, conversation: open } = chat.getState();
  const inList = list.conversations.find(({ partner }) => partner.id === bob.id);
  return [inList?.presence, open?.partner.id === bob.id ? open.presence : undefined];
}

describe('相手のプレゼンス(PRES-05)', () => {
  it('取得した値と、届いた変化を、一覧と、開いている会話に、同じ値で示す', async () => {
    await loadList([listed(bob, 2, { online: true, revision: 3 }), listed(carol, 1, { online: false, revision: 3 })]);
    chat.openListed(CONV);
    expect(shownPresences()).toEqual(['online', 'online']);

    chat.receive(presenceChange(bob, false, 4));
    expect(shownPresences()).toEqual(['offline', 'offline']);
    chat.receive(presenceChange(carol, true, 5));
    expect(shownPresences()).toEqual(['offline', 'offline']);
    expect(chat.getState().list.conversations).toEqual([row(bob, 2, 'offline'), row(carol, 1, 'online')]);
  });

  it('変化が届いても、一覧の並びと、開いている会話を変えず、何も求めない', async () => {
    await loadList([listed(carol, 2), listed(bob, 1)]);
    await openEstablished();
    const before = chat.getState();
    chat.receive(presenceChange(bob, true, 1));
    expect(chat.getState()).toEqual({
      ...before,
      list: { ...before.list, conversations: [row(carol, 2), row(bob, 1, 'online')] },
      conversation: { ...before.conversation, presence: 'online' },
    });
    expect([transport.lists, transport.listed, transport.finds, transport.histories].map((sent) => sent.length)).toEqual(
      [1, 0, 1, 1],
    );
  });

  it.each([
    ['一覧の応答より新しい変化が、先に届く', 5, 'online'],
    ['一覧の応答より古い変化が、先に届く', 3, 'offline'],
  ])('%s場合は、順を示す値が、大きいほうを示す', async (_label, revision, expected) => {
    chat.loadList();
    chat.receive(presenceChange(bob, true, revision));
    last(transport.lists).response.reply(
      ok({ conversations: [listed(bob, 1, { online: false, revision: 4 })], next: null }),
    );
    await settle();
    expect(shownPresences()).toEqual([expected, undefined]);
  });

  it('続く変化が、逆の順で届いた場合は、後に定めたプレゼンスを示す', async () => {
    await loadList([listed(bob, 1, { online: true, revision: 1 })]);
    chat.receive(presenceChange(bob, true, 3));
    chat.receive(presenceChange(bob, false, 2));
    expect(shownPresences()).toEqual(['online', undefined]);
  });

  it('1件分の応答が示した値も、同じ規則で合わせる', async () => {
    await openEstablished();
    arrive(bob, 2);
    chat.receive(presenceChange(bob, true, 5));
    last(transport.listed).response.reply(ok(listed(bob, 2, { online: false, revision: 4 })));
    await settle();
    expect(shownPresences()).toEqual(['online', 'online']);
  });

  it('一覧に取得していない会話の相手は、変化が届いた時から示す', async () => {
    await openEstablished();
    expect(shownPresences()).toEqual([undefined, null]);
    chat.receive(presenceChange(bob, true, 1));
    expect(shownPresences()).toEqual([undefined, 'online']);
  });

  it('会話を開く前に届いた、一覧にない相手の変化も、持つ', async () => {
    chat.receive(presenceChange(bob, true, 1));
    await openEstablished();
    expect(shownPresences()).toEqual([undefined, 'online']);
  });

  it('成立していない会話の相手には、示さない。成立して、一覧に加わると、示す', async () => {
    await openEmpty();
    expect(shownPresences()).toEqual([undefined, null]);
    deliver(message(1, { sentAt: at(1) }));
    expect(shownPresences()).toEqual([undefined, null]);
    last(transport.listed).response.reply(ok(listed(bob, 1, { online: true, revision: 1 })));
    await settle();
    expect(shownPresences()).toEqual(['online', 'online']);
  });

  it('成立していない会話を開いている間は、変化を得ていても、示さない', async () => {
    await openEmpty();
    chat.receive(presenceChange(bob, true, 1));
    expect(shownPresences()).toEqual([undefined, null]);
    deliver(message(1));
    expect(shownPresences()).toEqual([undefined, 'online']);
  });

  it('変化が届くと、状態が変わったことを知らせる', async () => {
    await loadList([listed(bob, 1)]);
    const seen: (ShownPresence | undefined)[] = [];
    chat.subscribe(({ list }) => seen.push(list.conversations[0]?.presence));
    chat.receive(presenceChange(bob, true, 1));
    expect(seen).toEqual(['online']);
  });
});

describe('復帰の取得(RCN-03、RCN-04)', () => {
  // settled は、復帰の取得が終わったことの知らせ。
  let settled: boolean[];

  beforeEach(() => {
    settled = [];
  });

  function prepare(): void {
    chat.prepare((complete) => settled.push(complete));
  }

  // 復帰の取得の、一覧の応答が届く。続きの位置は、断りがなければ、残っていないことを示す。
  async function replyList(conversations: ListedConversation[], next: string | null = null): Promise<void> {
    last(transport.lists).response.reply(ok({ conversations, next }));
    await settle();
  }

  // 最後に求めた履歴の応答が届く。
  async function replyHistory(messages: Message[], hasMore = false): Promise<void> {
    last(transport.histories).response.reply(ok({ messages, hasMore }));
    await settle();
  }

  it('一覧の最初と、開いている会話の履歴を、同時に求め、すべての応答を得ると知らせる。替えるまで、何も示さない', async () => {
    await loadList([listed(bob, 2)], 'next-1');
    await openEstablished([message(1)]);
    const before = chat.getState();
    prepare();
    expect(transport.lists.slice(1).map(({ after }) => after)).toEqual([null]);
    expect(transport.histories.slice(1)).toMatchObject([{ conversationId: CONV, before: null }]);

    // 相手のプロフィールも、替えるまで、示さない(RCN-06、AUTH-44)。
    const renamed = { ...bob, handle: 'bob2', displayName: '新しい Bob' };
    await replyList([listed(carol, 4), { ...listed(bob, 3), partner: renamed }]);
    expect(settled).toEqual([]);
    await replyHistory([message(1), message(2)]);
    expect(settled).toEqual([true]);
    expect(chat.getState()).toEqual(before);
    // ほかの操作で、状態が変わっても、示さない。
    chat.setDraft('入力中');
    expect(chat.getState()).toEqual({ ...before, conversation: { ...before.conversation, draft: '入力中' } });

    chat.commit();
    expect(listedIds()).toEqual([OTHER, CONV]);
    expect(positions()).toEqual([1, 2]);
    expect(conversation().partner).toEqual(renamed);
    expect(chat.getState().list.conversations[1]?.partner).toEqual(renamed);
  });

  it('会話を開いていない場合は、一覧だけを求める', async () => {
    prepare();
    await replyList([listed(bob, 1)]);
    expect(settled).toEqual([true]);
    chat.commit();
    expect(chat.getState()).toMatchObject({ list: { hasMore: false, failed: false }, conversation: null });
    expect(listedIds()).toEqual([CONV]);
    expect(transport.histories).toHaveLength(0);
  });

  it('取得していた一覧の続きと、遡ったメッセージを、残さない。続きは、求め直せる', async () => {
    await loadList([listed(carol, 5)], 'next-1');
    chat.loadMoreList();
    last(transport.lists).response.reply(ok({ conversations: [listed(dave, 1)], next: null }));
    await openEstablished([message(51)], true);
    chat.loadOlder();
    await replyHistory([message(50)]);
    expect(positions()).toEqual([50, 51]);

    prepare();
    await replyList([listed(bob, 6), listed(carol, 5)], 'next-2');
    await replyHistory([message(101), message(102)], true);
    chat.commit();
    expect(chat.getState().list).toMatchObject({ loading: false, hasMore: true });
    expect(listedIds()).toEqual([CONV, OTHER]);
    expect(positions()).toEqual([101, 102]);
    expect(conversation()).toMatchObject({ status: 'open', hasMore: true });

    chat.loadMoreList();
    expect(last(transport.lists).after).toBe('next-2');
    chat.loadOlder();
    expect(last(transport.histories).before).toBe(101);
  });

  it.each([
    ['最初', ok({ conversations: [listed(dave, 9)], next: 'late' })],
    ['最初', { kind: 'failed' } as const],
    ['続き', ok({ conversations: [listed(dave, 9)], next: 'late' })],
    ['続き', { kind: 'failed' } as const],
  ])('替える前に求めた一覧(%s)の応答を、後から届いても、加えない(%#)', async (which, result) => {
    if (which === '続き') {
      await loadList([listed(bob, 1)], 'next-1');
      chat.loadMoreList();
    } else {
      chat.loadList();
    }
    const old = last(transport.lists);
    prepare();
    await replyList([listed(bob, 2)], 'next-2');
    chat.commit();
    const replaced = chat.getState().list;
    expect(replaced).toEqual({ conversations: [row(bob, 2)], loading: false, hasMore: true, failed: false });

    old.response.reply(result);
    await settle();
    expect(chat.getState().list).toEqual(replaced);
    chat.loadMoreList();
    expect(last(transport.lists).after).toBe('next-2');
  });

  it.each([
    ['会話を開く', ok({ messages: [message(1)], hasMore: false })],
    ['会話を開く', { kind: 'failed' } as const],
    ['遡る', ok({ messages: [message(1)], hasMore: false })],
    ['遡る', { kind: 'failed' } as const],
    ['識別子を得た時の', ok({ messages: [message(1)], hasMore: false })],
    ['識別子を得た時の', { kind: 'failed' } as const],
  ])('替える前に求めた履歴(%s取得)の応答を、後から届いても、加えない(%#)', async (which, result) => {
    if (which === '会話を開く') {
      await find(bob, CONV);
    } else if (which === '遡る') {
      await openEstablished([message(2)], true);
      chat.loadOlder();
    } else {
      await openEmpty();
      deliver(message(2));
    }
    const old = last(transport.histories);
    prepare();
    await replyList([listed(bob, 2)]);
    await replyHistory([message(51), message(52)], true);
    chat.commit();
    const replaced = conversation();
    expect(replaced).toMatchObject({ status: 'open', loadingOlder: false, hasMore: true, notice: null });
    expect(positions()).toEqual([51, 52]);

    old.response.reply(result);
    await settle();
    expect(conversation()).toEqual(replaced);
  });

  it('入力中の本文、送信を完了できなかったことの表示、送り直しの識別子、世代を保つ。送り直さない(RCN-07、MSG-08)', async () => {
    await openEstablished([message(1)]);
    const { generation } = conversation();
    chat.setDraft('本文');
    chat.send();
    await vi.advanceTimersByTimeAsync(10_000);
    expect(conversation().sendNotice).toBe('incomplete');

    // 応答が届かなかった送信は、保管されていた。
    prepare();
    await replyList([listed(bob, 2)]);
    const sent = message(2, { senderId: alice.id, body: '本文' });
    await replyHistory([message(1), sent]);
    chat.commit();
    expect(positions()).toEqual([1, 2]);
    expect(conversation()).toMatchObject({ generation, draft: '本文', sending: false, sendNotice: 'incomplete' });
    expect(transport.sends).toHaveLength(1);

    chat.send();
    expect(last(transport.sends).sendId).toBe('send-1');
    last(transport.sends).response.reply(ok(sent));
    await settle();
    expect(positions()).toEqual([1, 2]);
    expect(conversation()).toMatchObject({ draft: '', sendNotice: null });
  });

  it('応答を待っている送信は、替えた後も待ち、完了したメッセージを示す', async () => {
    await openEstablished([message(1)]);
    chat.setDraft('本文');
    chat.send();
    prepare();
    await replyList([listed(bob, 1)]);
    await replyHistory([message(1)]);
    chat.commit();
    expect(conversation()).toMatchObject({ draft: '本文', sending: true });

    last(transport.sends).response.reply(ok(message(2, { senderId: alice.id })));
    await settle();
    expect(positions()).toEqual([1, 2]);
    expect(conversation()).toMatchObject({ draft: '', sending: false });
  });

  it('一覧を読み込めなかったことの表示を、やめる', async () => {
    await loadList([listed(carol, 1)], 'next-1');
    chat.loadMoreList();
    last(transport.lists).response.reply({ kind: 'failed' });
    arrive(bob, 3);
    last(transport.listed).response.reply({ kind: 'failed' });
    await settle();
    expect(chat.getState().list.failed).toBe(true);

    prepare();
    await replyList([listed(carol, 1)], 'next-2');
    expect(chat.getState().list.failed).toBe(true);
    chat.commit();
    expect(chat.getState().list).toMatchObject({ loading: false, hasMore: true, failed: false });

    // やり直すものは、ない。
    chat.retryList();
    expect(transport.lists).toHaveLength(3);
    expect(transport.listed).toHaveLength(1);
  });

  it('応答を待つ1件分の取得は、そのままにし、替えた後の一覧に、届いた日時で加える', async () => {
    await loadList([listed(carol, 1)]);
    arrive(bob, 3);
    last(transport.listed).response.reply({ kind: 'failed' });
    await settle();
    chat.retryList();
    prepare();
    await replyList([listed(carol, 1)]);
    chat.commit();
    expect(chat.getState().list).toMatchObject({ conversations: [row(carol, 1)], failed: false });

    last(transport.listed).response.reply(ok(listed(bob, 2)));
    await settle();
    expect(chat.getState().list.conversations).toEqual([row(bob, 3), row(carol, 1)]);
  });

  it.each([
    ['会話を開く', 'failed'],
    ['遡る', 'open'],
    ['識別子を得た時の', 'open'],
  ])('履歴の取得(%s)が、完了しなかった会話も、取得し直し、その表示を、やめる', async (which, status) => {
    if (which === '会話を開く') {
      await find(bob, CONV);
    } else if (which === '遡る') {
      await openEstablished([message(2)], true);
      chat.loadOlder();
    } else {
      await openEmpty();
      deliver(message(2));
    }
    last(transport.histories).response.reply({ kind: 'failed' });
    await settle();
    const { notice, historyLost } = conversation();
    expect(conversation().status).toBe(status);
    expect(notice !== null || historyLost).toBe(true);

    prepare();
    await replyList([listed(bob, 2)]);
    await replyHistory([message(1), message(2)]);
    chat.commit();
    expect(conversation()).toMatchObject({ status: 'open', notice: null, historyLost: false, hasMore: false });
    expect(positions()).toEqual([1, 2]);
  });

  it.each([
    ['別の会話', carol, OTHER],
    ['同じ会話', bob, CONV],
  ])('待つ間に、%sを開いた場合は、開いた会話を示し、先に求めた履歴では、替えない', async (_label, partner, id) => {
    await openEstablished([message(1)]);
    prepare();
    const held = last(transport.histories);
    await find(partner, id);
    held.response.reply(ok({ messages: [message(7)], hasMore: true }));
    await replyList([listed(bob, 2), listed(carol, 1)]);
    expect(settled).toEqual([true]);
    const opened = conversation();
    chat.commit();
    expect(listedIds()).toEqual([CONV, OTHER]);
    // 変わるのは、取得した一覧で得た、相手のプレゼンスだけである(PRES-05)。
    expect(conversation()).toEqual({ ...opened, presence: 'offline' });
    expect(opened).toMatchObject({ status: 'opening', partner });

    // 開いた会話の、履歴の応答は、受け取る。
    await replyHistory([message(3, { conversationId: id })]);
    expect(conversation().status).toBe('open');
    expect(positions()).toEqual([3]);
  });

  it('成立していない会話で、相手との会話が、一覧にある場合は、その会話として、履歴を示す', async () => {
    await openEmpty();
    chat.setDraft('入力中');
    const { generation } = conversation();
    prepare();
    expect(transport.histories).toHaveLength(0);
    // 相手が、識別名を変えていても、識別する値で見つける。
    await replyList([listed(carol, 3), { ...listed(bob, 2), partner: { ...bob, handle: 'bob2' } }], 'next-1');
    expect(settled).toEqual([]);
    expect(transport.histories).toMatchObject([{ conversationId: CONV, before: null }]);
    await replyHistory([message(1), message(2)]);
    expect(settled).toEqual([true]);
    expect(conversation()).toMatchObject({ conversationId: null, messages: [] });

    chat.commit();
    expect(conversation()).toMatchObject({ conversationId: CONV, generation, draft: '入力中', hasMore: false });
    expect(positions()).toEqual([1, 2]);
    chat.send();
    expect(last(transport.sends).target).toEqual({ conversationId: CONV });
    expect(transport.finds).toHaveLength(1);
  });

  it.each(['届く', '送信を完了する'])(
    '成立していない会話で、相手との会話が、一覧にない場合は、続きを求めず、そのまま示す。メッセージが%sと、履歴を取得して示す',
    async (how) => {
      await openEmpty();
      prepare();
      await replyList([listed(carol, 3)], 'next-1');
      expect(settled).toEqual([true]);
      const before = conversation();
      chat.commit();
      expect(conversation()).toEqual(before);
      expect(transport.lists).toHaveLength(1);
      expect(transport.histories).toHaveLength(0);

      if (how === '届く') {
        deliver(message(3));
      } else {
        chat.setDraft('本文');
        chat.send();
        last(transport.sends).response.reply(ok(message(3, { senderId: alice.id })));
        await settle();
      }
      await replyHistory([message(1), message(2), message(3)]);
      expect(positions()).toEqual([1, 2, 3]);
    },
  );

  it('成立していない会話で、相手が見つからず、待つ間に、送信を完了した場合は、その履歴の応答を、受け取る', async () => {
    await openEmpty();
    prepare();
    chat.setDraft('本文');
    chat.send();
    last(transport.sends).response.reply(ok(message(2, { senderId: alice.id })));
    await settle();
    await replyList([listed(carol, 3)]);
    chat.commit();
    expect(positions()).toEqual([2]);
    await replyHistory([message(1), message(2)]);
    expect(positions()).toEqual([1, 2]);
  });

  it('求めた後に、相手の特定の応答が届いて開いた、成立していない会話は、替える時に、一覧から相手を探し、履歴を求めて示す(MSG-19)', async () => {
    await find(carol, OTHER);
    await replyHistory([message(1, { conversationId: OTHER, senderId: carol.id })]);
    chat.setHandle(bob.handle);
    chat.find();
    prepare();
    // 応答(成立していない)より後、新しい接続の登録より前に、相手が、最初のメッセージを送っていた。
    last(transport.finds).response.reply(ok({ partner: bob, conversationId: null }));
    await settle();
    chat.setDraft('入力中');
    const { generation } = conversation();
    await replyHistory([message(2, { conversationId: OTHER, senderId: carol.id })]);
    await replyList([listed(bob, 2), listed(carol, 1)]);
    expect(settled).toEqual([true]);
    expect(conversation()).toMatchObject({ partner: bob, conversationId: null, messages: [] });
    const asked = transport.histories.length;

    chat.commit();
    expect(conversation()).toMatchObject({ partner: bob, conversationId: CONV, generation, draft: '入力中' });
    expect(transport.histories.slice(asked)).toMatchObject([{ conversationId: CONV, before: null }]);
    // 持っていた配信と合わせて、1回だけ示し、重ねて求めない。
    deliver(message(2));
    await replyHistory([message(1), message(2)]);
    expect(positions()).toEqual([1, 2]);
    expect(transport.histories).toHaveLength(asked + 1);
  });

  it('取得より後に、送信を完了したメッセージを残し、持っていた配信と合わせて、1回だけ、順序の通りに示す(MSG-19)', async () => {
    await loadList([listed(carol, 2), listed(bob, 1)]);
    await openEstablished([message(1, { sentAt: at(1) })]);
    prepare();
    await replyList([listed(carol, 2), listed(bob, 1)]);
    await replyHistory([message(1, { sentAt: at(1) }), message(2, { sentAt: at(1) })]);
    chat.setDraft('本文');
    chat.send();
    const sent = message(4, { senderId: alice.id, sentAt: at(5) });
    last(transport.sends).response.reply(ok(sent));
    await settle();

    chat.commit();
    expect(positions()).toEqual([1, 2, 4]);
    expect(chat.getState().list.conversations).toEqual([row(bob, 5), row(carol, 2)]);

    // 取得の前後に保管されたメッセージの、配信。
    deliver(message(2, { sentAt: at(1) }));
    deliver(message(3, { sentAt: at(4) }));
    deliver(sent);
    expect(positions()).toEqual([1, 2, 3, 4]);
    expect(chat.getState().list.conversations).toEqual([row(bob, 5), row(carol, 2)]);
  });

  it.each([
    ['一覧', { kind: 'failed' } as const],
    ['一覧', { kind: 'unreachable' } as const],
    ['一覧', null],
    ['履歴', { kind: 'failed' } as const],
    ['履歴', { kind: 'unreachable' } as const],
    ['履歴', null],
  ])('%sの取得が、完了しない場合は、知らせ、結果を捨て、何も変えない(%#)', async (which, result) => {
    await loadList([listed(carol, 1)]);
    await openEstablished([message(1)]);
    const before = chat.getState();
    prepare();
    if (which === '一覧') await replyHistory([message(1), message(2)]);
    else await replyList([listed(bob, 2)]);
    expect(settled).toEqual([]);
    // null は、応答が届かない場合である(CMN-08)。
    if (result === null) await vi.advanceTimersByTimeAsync(10_000);
    else if (which === '一覧') last(transport.lists).response.reply(result);
    else last(transport.histories).response.reply(result);
    await settle();
    expect(settled).toEqual([false]);
    chat.commit();
    expect(chat.getState()).toEqual(before);
  });

  it('履歴の取得が、拒否された場合は、完了した取得として扱い、会話を開く操作が、拒否された場合と、同じに示す(MSG-16)', async () => {
    await openEstablished([message(1)], true);
    chat.loadOlder();
    prepare();
    await replyList([listed(carol, 1)]);
    last(transport.histories).response.reply(rejected('not_found'));
    await settle();
    expect(settled).toEqual([true]);
    expect(conversation().status).toBe('open');
    chat.commit();
    expect(listedIds()).toEqual([OTHER]);
    expect(conversation()).toMatchObject({
      status: 'failed',
      notice: 'conversationNotFound',
      messages: [],
      hasMore: null,
      loadingOlder: false,
    });
  });

  it('一覧の取得が、拒否された場合は、履歴だけを替え、一覧は、読み込めなかったことを示す。やり直すと、最初から取得して替える', async () => {
    await loadList([listed(carol, 2)], 'next-1');
    chat.loadMoreList();
    const old = last(transport.lists);
    await openEstablished([message(1)]);
    prepare();
    last(transport.lists).response.reply(rejected('invalid_input'));
    await replyHistory([message(2)]);
    expect(settled).toEqual([true]);
    chat.commit();
    expect(positions()).toEqual([2]);
    const shown = { conversations: [row(carol, 2, null)], loading: false, hasMore: true, failed: true };
    expect(chat.getState().list).toEqual(shown);
    old.response.reply(ok({ conversations: [listed(dave, 1)], next: null }));
    await settle();
    expect(chat.getState().list).toEqual(shown);

    chat.retryList();
    expect(last(transport.lists).after).toBeNull();
    await replyList([listed(bob, 3)], 'next-2');
    expect(chat.getState().list).toEqual({
      conversations: [row(bob, 3)],
      loading: false,
      hasMore: true,
      failed: false,
    });

    // その後の続きは、合わせる。
    chat.loadMoreList();
    expect(last(transport.lists).after).toBe('next-2');
    await replyList([listed(carol, 2)]);
    expect(listedIds()).toEqual([CONV, OTHER]);
  });

  it('プレゼンスは、替えるまで、切れる前の値を示し続け、替えると、順を示す値が小さくても、取得した値を示す(PRES-05)', async () => {
    await loadList([listed(bob, 1, { online: true, revision: 90 })]);
    await openEstablished();
    prepare();
    // サーバーの再起動の後は、順を示す値が、始めに戻る。
    await replyList([listed(bob, 1, { online: false, revision: 2 })]);
    await replyHistory([message(1)]);
    expect(shownPresences()).toEqual(['online', 'online']);

    chat.commit();
    expect(shownPresences()).toEqual(['offline', 'offline']);
  });

  it.each([
    ['新しい', 3, 'online'],
    ['古い', 1, 'offline'],
  ])('復帰まで持たれた変化が、取得した値より%s場合も、順を示す値で合わせる(PRES-05)', async (_label, revision, expected) => {
    await loadList([listed(bob, 1, { online: true, revision: 90 })]);
    prepare();
    await replyList([listed(bob, 1, { online: false, revision: 2 })]);
    chat.commit();
    chat.receive(presenceChange(bob, true, revision));
    expect(shownPresences()).toEqual([expected, undefined]);
  });

  it('切れている間に、1件分の取得で得た値も、替える時に捨てる。取得した一覧にない相手には、示さない(PRES-05)', async () => {
    await openEstablished();
    arrive(bob, 2);
    last(transport.listed).response.reply(ok(listed(bob, 2, { online: true, revision: 1 })));
    await settle();
    expect(shownPresences()).toEqual(['online', 'online']);
    prepare();
    await replyList([listed(carol, 3)], 'next-1');
    await replyHistory([message(1), message(2)]);
    chat.commit();
    expect(shownPresences()).toEqual([undefined, null]);
  });

  it('一覧の取得が、拒否された場合も、切れる前のプレゼンスを捨てる(PRES-05)', async () => {
    await loadList([listed(bob, 1, { online: true, revision: 1 })]);
    await openEstablished();
    prepare();
    last(transport.lists).response.reply(rejected('invalid_input'));
    await replyHistory([message(1)]);
    expect(settled).toEqual([true]);
    chat.commit();
    expect(shownPresences()).toEqual([null, null]);
  });

  it('捨てた後は、応答が届いても、知らせず、替えない。得ていた結果も、替えない', async () => {
    await loadList([listed(carol, 1)]);
    const before = chat.getState();
    prepare();
    chat.cancel();
    await replyList([listed(bob, 2)]);
    expect(settled).toEqual([]);
    chat.commit();
    expect(chat.getState()).toEqual(before);

    prepare();
    await replyList([listed(bob, 2)]);
    expect(settled).toEqual([true]);
    chat.cancel();
    chat.commit();
    expect(chat.getState()).toEqual(before);
  });

  it('重ねて求めると、前のものを捨てる', async () => {
    prepare();
    const old = last(transport.lists);
    prepare();
    old.response.reply({ kind: 'failed' });
    await settle();
    expect(settled).toEqual([]);
    await replyList([listed(bob, 2)]);
    expect(settled).toEqual([true]);
    chat.commit();
    expect(listedIds()).toEqual([CONV]);
  });

  it('ログインが要ることを示して拒否された場合は、そのことを知らせ、取得が終わったことを、知らせない(RCN-05)', async () => {
    const onLoginRequired = vi.fn();
    chat = createChat({ transport, newSendId: sendIds(), me: alice, onLoginRequired });
    prepare();
    last(transport.lists).response.reply(rejected('login_required'));
    await settle();
    expect(onLoginRequired).toHaveBeenCalledOnce();
    expect(settled).toEqual([]);
  });
});

describe('状態の知らせ', () => {
  it('状態が変わるたびに、知らせる。やめた後は、知らせない', async () => {
    const seen: boolean[] = [];
    const unsubscribe = chat.subscribe((state) => seen.push(state.finding));
    await find(bob, null);
    // 識別名の入力、要求、応答、会話を開いたことの、4回である。
    expect(seen).toEqual([false, true, false, false]);

    unsubscribe();
    chat.setDraft('本文');
    expect(seen).toHaveLength(4);
  });
});
