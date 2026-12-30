import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { createChat, type Chat, type ConversationState } from './chat';
import {
  alice,
  bob,
  carol,
  CONV,
  delivery,
  FakeTransport,
  last,
  message,
  ok,
  OTHER,
  rejected,
  sendIds,
  settle,
} from './testing';
import type { Message, Profile } from './types';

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

// 識別名を入力して、相手を特定する。conversationId は、応答が示す、会話の識別子である。
async function find(partner: Profile, conversationId: string | null): Promise<void> {
  chat.setHandle(partner.handle);
  chat.find();
  last(transport.finds).response.reply(ok({ partner, conversationId }));
  await settle();
}

// Bob との、成立していない会話を開いた状態にする。
async function openEmpty(): Promise<void> {
  await find(bob, null);
  chat.openConversation();
}

// Bob との、成立している会話を、履歴とともに開いた状態にする。
async function openEstablished(messages: Message[] = [message(1)], hasMore = false): Promise<void> {
  await find(bob, CONV);
  chat.openConversation();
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
  it('入力された識別名で、会話を求め、示されたプロフィールを示す。会話は、開くまで、示さない', async () => {
    chat.setHandle('bob');
    chat.find();
    expect(last(transport.finds).handle).toBe('bob');
    expect(chat.getState()).toMatchObject({ finding: true, partner: null });
    // 応答を待つ間は、重ねて求めない。
    chat.find();
    expect(transport.finds).toHaveLength(1);

    last(transport.finds).response.reply(ok({ partner: bob, conversationId: null }));
    await settle();
    expect(chat.getState()).toMatchObject({ handle: 'bob', finding: false, findNotice: null, partner: bob });
    expect(chat.getState().conversation).toBeNull();
  });

  it('識別名を、送る前に検証しない', () => {
    chat.setHandle(' Bob ');
    chat.find();
    expect(last(transport.finds).handle).toBe(' Bob ');
  });

  it('画面の記述として解釈されうる表示名を、そのまま持つ(AUTH-27)', async () => {
    const partner = { ...bob, displayName: '<b>Bob</b>&amp;<img src=x onerror=alert(1)>' };
    await find(partner, null);
    expect(chat.getState().partner).toEqual(partner);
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
  ])('完了しなかった場合は、理由を示し、前に特定した相手を、示さない。やり直せる(%#)', async (result, notice) => {
    await find(bob, null);
    chat.find();
    last(transport.finds).response.reply(result);
    await settle();
    expect(chat.getState()).toMatchObject({ finding: false, findNotice: notice, partner: null });
    chat.openConversation();
    expect(chat.getState().conversation).toBeNull();

    chat.find();
    expect(chat.getState()).toMatchObject({ finding: true, findNotice: null });
  });

  it('応答は、10秒の直前までは、受け取る(CMN-08)', async () => {
    chat.find();
    await vi.advanceTimersByTimeAsync(9_999);
    expect(chat.getState().finding).toBe(true);
    last(transport.finds).response.reply(ok({ partner: bob, conversationId: null }));
    await settle();
    expect(chat.getState()).toMatchObject({ partner: bob, findNotice: null });
  });

  it('10秒のうちに、応答が届かない場合は、完了できなかったことを示す。後に届いた応答で、表示を変えない(CMN-08)', async () => {
    chat.find();
    await vi.advanceTimersByTimeAsync(10_000);
    expect(chat.getState()).toMatchObject({ finding: false, findNotice: 'incomplete' });
    last(transport.finds).response.reply(ok({ partner: bob, conversationId: CONV }));
    await settle();
    expect(chat.getState()).toMatchObject({ partner: null, findNotice: 'incomplete' });
  });

  it('別の相手を特定する間も、開いている会話を、示し続ける', async () => {
    await openEstablished();
    await find(carol, null);
    expect(conversation().partner).toEqual(bob);
    deliver(message(2));
    expect(positions()).toEqual([1, 2]);
  });
});

describe('会話を開く(CNV-01、MSG-15)', () => {
  it('成立していない会話は、メッセージのない会話として示し、履歴を求めない。会話を、求め直さない', async () => {
    await openEmpty();
    expect(conversation()).toMatchObject({ status: 'open', partner: bob, messages: [], hasMore: null, notice: null });
    expect(transport.histories).toHaveLength(0);
    expect(transport.finds).toHaveLength(1);
  });

  it('成立している会話は、履歴を求めて、示す。会話を、求め直さない', async () => {
    await find(bob, CONV);
    chat.openConversation();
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
    chat.openConversation();
    last(transport.histories).response.reply(result);
    await settle();
    expect(conversation()).toMatchObject({ status: 'failed', notice, historyLost: false });

    chat.openConversation();
    expect(conversation()).toMatchObject({ status: 'opening', notice: null });
    last(transport.histories).response.reply(ok({ messages: [message(1)], hasMore: false }));
    await settle();
    expect(positions()).toEqual([1]);
  });

  it('会話を開き直すと、前の会話についての、要求の結果を捨てる', async () => {
    await find(bob, CONV);
    chat.openConversation();
    const first = last(transport.histories);
    await find(carol, null);
    chat.openConversation();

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

  it('会話を開いていない間に届いたメッセージは、何も起こさない', () => {
    deliver(message(1));
    expect(chat.getState()).toMatchObject({ partner: null, conversation: null });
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

    chat.openConversation();
    expect(last(transport.histories)).toMatchObject({ conversationId: CONV, before: null });
    last(transport.histories).response.reply(ok({ messages: [message(1)], hasMore: false }));
    await settle();
    expect(positions()).toEqual([1]);
    expect(transport.finds).toHaveLength(1);
  });

  it('待つ間に、ほかの会話のメッセージだけが届いた場合は、成立していない会話として示す。控えは、次に、持ち越さない', async () => {
    chat.find();
    deliverFromCarol();
    last(transport.finds).response.reply(ok({ partner: bob, conversationId: null }));
    await settle();
    chat.openConversation();
    expect(conversation()).toMatchObject({ status: 'open', partner: bob });

    await find(carol, null);
    chat.openConversation();
    expect(conversation()).toMatchObject({ status: 'open', partner: carol });
    expect(transport.histories).toHaveLength(0);
  });

  it('相手を特定した後、開く前に、最初のメッセージが届いた場合も、開いた会話が、履歴を示す', async () => {
    await find(bob, null);
    deliver(message(1));
    chat.openConversation();
    expect(conversation().status).toBe('opening');
    expect(last(transport.histories).conversationId).toBe(CONV);
  });

  it('履歴の応答を待つ間に届いたメッセージを、欠かさない', async () => {
    await find(bob, CONV);
    chat.openConversation();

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

    // 開き直すと、分かった識別子で、履歴を求める。
    chat.openConversation();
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

    // 開き直すと、分かった識別子で、履歴を求める。会話は、求め直さない。
    chat.openConversation();
    expect(conversation().status).toBe('opening');
    expect(last(transport.histories).conversationId).toBe(CONV);
    expect(transport.finds).toHaveLength(1);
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

    await find(carol, null);
    // 会話を開くまでは、保つ。
    expect(conversation()).toMatchObject({ draft: '本文', sendNotice: 'incomplete' });
    chat.openConversation();
    expect(conversation()).toMatchObject({ draft: '', sendNotice: null });
    chat.setDraft('本文');
    chat.send();
    expect(last(transport.sends)).toMatchObject({ target: { partner: 'carol', partnerId: carol.id }, sendId: 'send-2' });
  });

  it('応答を待つ間に、会話を開き直すと、前の会話の、送信の結果を捨てる', async () => {
    await openEstablished();
    chat.setDraft('本文');
    chat.send();
    const first = last(transport.sends);

    await find(carol, null);
    chat.openConversation();
    first.response.reply(ok(message(2, { senderId: alice.id, body: '本文' })));
    await settle();
    expect(conversation()).toMatchObject({ partner: carol, messages: [], sending: false });
    expect(transport.histories).toHaveLength(1);
  });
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

describe('状態の知らせ', () => {
  it('状態が変わるたびに、知らせる。やめた後は、知らせない', async () => {
    const seen: boolean[] = [];
    const unsubscribe = chat.subscribe((state) => seen.push(state.finding));
    await find(bob, null);
    // 識別名の入力、要求、応答の、3回である。
    expect(seen).toEqual([false, true, false]);

    unsubscribe();
    chat.openConversation();
    expect(seen).toHaveLength(3);
  });
});
