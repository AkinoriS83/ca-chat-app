import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { createChat, type Chat, type ConversationState } from './chat';
import type { History, Message, Result, SendTarget, Stream, Transport } from './types';

// 状態と手順のテスト。通信を、偽の実装に替え、時計を進める(ADR-0006「テストの割り当て」)。

interface Pending<T> {
  promise: Promise<Result<T>>;
  reply(result: Result<T>): void;
}

function pending<T>(): Pending<T> {
  let reply: (result: Result<T>) => void = () => {};
  const promise = new Promise<Result<T>>((resolve) => {
    reply = resolve;
  });
  return { promise, reply };
}

function ok<T>(value: T): Result<T> {
  return { kind: 'ok', value };
}

function rejected(code: string): Result<never> {
  return { kind: 'rejected', code };
}

// FakeTransport は、要求を覚え、テストが決めた時点で、結果を返す。
class FakeTransport implements Transport {
  streams: { user: string; deliver: (message: Message) => void; opened: Pending<void>; closed: boolean }[] = [];
  finds: { user: string; partner: string; response: Pending<string | null> }[] = [];
  sends: { user: string; target: SendTarget; sendId: string; body: string; response: Pending<Message> }[] = [];
  histories: { user: string; conversationId: string; before: number | null; response: Pending<History> }[] = [];

  openStream(user: string, onMessage: (message: Message) => void): Stream {
    const entry = { user, deliver: onMessage, opened: pending<void>(), closed: false };
    this.streams.push(entry);
    return {
      opened: entry.opened.promise,
      close: () => {
        entry.closed = true;
      },
    };
  }

  findConversation(user: string, partner: string): Promise<Result<string | null>> {
    const response = pending<string | null>();
    this.finds.push({ user, partner, response });
    return response.promise;
  }

  sendMessage(user: string, target: SendTarget, sendId: string, body: string): Promise<Result<Message>> {
    const response = pending<Message>();
    this.sends.push({ user, target, sendId, body, response });
    return response.promise;
  }

  readHistory(user: string, conversationId: string, before: number | null): Promise<Result<History>> {
    const response = pending<History>();
    this.histories.push({ user, conversationId, before, response });
    return response.promise;
  }
}

function last<T>(items: T[]): T {
  const item = items[items.length - 1];
  if (item === undefined) throw new Error('要求が、送られていない');
  return item;
}

const CONV = 'conv-alice-bob';
const OTHER = 'conv-alice-carol';

function message(position: number, overrides: Partial<Message> = {}): Message {
  return {
    conversationId: CONV,
    position,
    senderId: 'bob',
    sentAt: '2026-12-27T03:04:05.678Z',
    body: `本文 ${position}`,
    ...overrides,
  };
}

// 約束の続きを、進める。時計は、進めない。
async function settle(): Promise<void> {
  await vi.advanceTimersByTimeAsync(0);
}

let transport: FakeTransport;
let chat: Chat;
let sendIds: number;

beforeEach(() => {
  vi.useFakeTimers();
  transport = new FakeTransport();
  sendIds = 0;
  chat = createChat({
    transport,
    newSendId: () => {
      sendIds += 1;
      return `send-${sendIds}`;
    },
  });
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

// Alice として、配信の接続が成り立った状態にする。
async function connectAsAlice(): Promise<void> {
  chat.selectUser('alice');
  last(transport.streams).opened.reply(ok(undefined));
  await settle();
}

// Bob との、成立していない会話を開いた状態にする。
async function openEmpty(): Promise<void> {
  await connectAsAlice();
  chat.openConversation('bob');
  last(transport.finds).response.reply(ok(null));
  await settle();
}

// Bob との、成立している会話を、履歴とともに開いた状態にする。
async function openEstablished(messages: Message[] = [message(1)], hasMore = false): Promise<void> {
  await connectAsAlice();
  chat.openConversation('bob');
  last(transport.finds).response.reply(ok(CONV));
  await settle();
  last(transport.histories).response.reply(ok({ messages, hasMore }));
  await settle();
}

function deliver(item: Message): void {
  last(transport.streams).deliver(item);
}

describe('利用者を選ぶ(AUTH-02)', () => {
  it('配信の接続が成り立った時点で、操作する利用者と、自分を除く相手を示す', async () => {
    expect(chat.getState().users.map((user) => user.name)).toEqual(['Alice', 'Bob', 'Carol']);

    chat.selectUser('alice');
    expect(transport.streams).toHaveLength(1);
    expect(last(transport.streams).user).toBe('alice');
    expect(chat.getState()).toMatchObject({ actor: null, connecting: true, connectFailed: false });

    last(transport.streams).opened.reply(ok(undefined));
    await settle();
    const state = chat.getState();
    expect(state.actor?.name).toBe('Alice');
    expect(state.connecting).toBe(false);
    expect(state.partners.map((user) => user.id)).toEqual(['bob', 'carol']);
  });

  it('接続が成り立たなかった場合は、そのことを示して、接続を閉じ、選び直せる', async () => {
    chat.selectUser('alice');
    last(transport.streams).opened.reply({ kind: 'unreachable' });
    await settle();
    expect(chat.getState()).toMatchObject({ actor: null, connecting: false, connectFailed: true });
    expect(last(transport.streams).closed).toBe(true);

    chat.selectUser('bob');
    expect(chat.getState()).toMatchObject({ connecting: true, connectFailed: false });
    last(transport.streams).opened.reply(ok(undefined));
    await settle();
    expect(chat.getState().actor?.id).toBe('bob');
  });

  it('10秒のうちに成り立たなかった接続を、閉じる。その後に成り立っても、表示を変えない(CMN-08)', async () => {
    chat.selectUser('alice');
    await vi.advanceTimersByTimeAsync(9_999);
    expect(chat.getState()).toMatchObject({ connecting: true, connectFailed: false });
    expect(last(transport.streams).closed).toBe(false);

    await vi.advanceTimersByTimeAsync(1);
    expect(chat.getState()).toMatchObject({ actor: null, connecting: false, connectFailed: true });
    expect(last(transport.streams).closed).toBe(true);

    last(transport.streams).opened.reply(ok(undefined));
    await settle();
    expect(chat.getState()).toMatchObject({ actor: null, connectFailed: true });
  });

  it('接続を待つ間と、選んだ後は、選び直せない', async () => {
    chat.selectUser('alice');
    chat.selectUser('bob');
    expect(transport.streams).toHaveLength(1);

    last(transport.streams).opened.reply(ok(undefined));
    await settle();
    chat.selectUser('bob');
    expect(transport.streams).toHaveLength(1);
    expect(chat.getState().actor?.id).toBe('alice');
  });

  it('利用者を選ぶまでは、会話を開けない', () => {
    chat.openConversation('bob');
    expect(transport.finds).toHaveLength(0);
    expect(chat.getState().conversation).toBeNull();
  });
});

describe('会話を開く(CNV-02、MSG-15)', () => {
  it('成立していない会話は、メッセージのない会話として示し、履歴を求めない', async () => {
    await connectAsAlice();
    chat.openConversation('bob');
    expect(conversation()).toMatchObject({ status: 'opening', partner: { name: 'Bob' } });
    expect(last(transport.finds)).toMatchObject({ user: 'alice', partner: 'bob' });

    last(transport.finds).response.reply(ok(null));
    await settle();
    expect(conversation()).toMatchObject({ status: 'open', messages: [], hasMore: null, notice: null });
    expect(transport.histories).toHaveLength(0);
  });

  it('成立している会話は、履歴を求めて、示す', async () => {
    await connectAsAlice();
    chat.openConversation('bob');
    last(transport.finds).response.reply(ok(CONV));
    await settle();
    expect(conversation().status).toBe('opening');
    expect(last(transport.histories)).toMatchObject({ user: 'alice', conversationId: CONV, before: null });

    last(transport.histories).response.reply(ok({ messages: [message(1), message(2)], hasMore: true }));
    await settle();
    expect(conversation()).toMatchObject({ status: 'open', hasMore: true });
    expect(positions()).toEqual([1, 2]);
  });

  it.each([
    ['not_found', 'partnerNotFound'],
    ['partner_is_self', 'partnerIsSelf'],
    ['unknown_user', 'unknownUser'],
    ['unreadable', 'incomplete'],
    ['forbidden', 'incomplete'],
    ['invalid_input', 'incomplete'],
  ])('会話を求める要求が、%s で拒否された場合は、%s を示す', async (code, notice) => {
    await connectAsAlice();
    chat.openConversation('bob');
    last(transport.finds).response.reply(rejected(code));
    await settle();
    expect(conversation()).toMatchObject({ status: 'failed', notice, historyLost: false });
  });

  it.each([
    [rejected('not_found'), 'conversationNotFound'],
    [rejected('unknown_user'), 'unknownUser'],
    [{ kind: 'failed' } as const, 'incomplete'],
    [{ kind: 'unreachable' } as const, 'incomplete'],
  ])('会話を開く時の履歴の取得が、完了しなかった場合は、理由を示す(%#)', async (result, notice) => {
    await connectAsAlice();
    chat.openConversation('bob');
    last(transport.finds).response.reply(ok(CONV));
    await settle();
    last(transport.histories).response.reply(result);
    await settle();
    expect(conversation()).toMatchObject({ status: 'failed', notice, historyLost: false });
  });

  it('失敗(CMN-07)と、到達できない場合(CMN-09)は、操作を完了できなかったことを示し、やり直せる', async () => {
    await connectAsAlice();
    chat.openConversation('bob');
    last(transport.finds).response.reply({ kind: 'failed' });
    await settle();
    expect(conversation()).toMatchObject({ status: 'failed', notice: 'incomplete' });

    chat.openConversation('bob');
    last(transport.finds).response.reply({ kind: 'unreachable' });
    await settle();
    expect(conversation()).toMatchObject({ status: 'failed', notice: 'incomplete' });

    chat.openConversation('bob');
    expect(conversation()).toMatchObject({ status: 'opening', notice: null });
    last(transport.finds).response.reply(ok(null));
    await settle();
    expect(conversation()).toMatchObject({ status: 'open', notice: null });
  });

  it('応答は、10秒の直前までは、受け取る(CMN-08)', async () => {
    await connectAsAlice();
    chat.openConversation('bob');
    await vi.advanceTimersByTimeAsync(9_999);
    expect(conversation().status).toBe('opening');
    last(transport.finds).response.reply(ok(null));
    await settle();
    expect(conversation()).toMatchObject({ status: 'open', notice: null });
  });

  it('10秒のうちに、応答が届かない場合は、完了できなかったことを示す。後に届いた応答で、表示を変えない(CMN-08)', async () => {
    await connectAsAlice();
    chat.openConversation('bob');
    await vi.advanceTimersByTimeAsync(10_000);
    expect(conversation()).toMatchObject({ status: 'failed', notice: 'incomplete' });

    last(transport.finds).response.reply(ok(CONV));
    await settle();
    expect(conversation()).toMatchObject({ status: 'failed', notice: 'incomplete' });
    expect(transport.histories).toHaveLength(0);
  });

  it('会話を開き直すと、前の会話についての、要求の結果を捨てる', async () => {
    await connectAsAlice();
    chat.openConversation('bob');
    const first = last(transport.finds);
    chat.openConversation('carol');
    const second = last(transport.finds);

    first.response.reply(ok(CONV));
    await settle();
    expect(transport.histories).toHaveLength(0);
    expect(conversation()).toMatchObject({ status: 'opening', partner: { name: 'Carol' } });

    second.response.reply(ok(OTHER));
    await settle();
    expect(last(transport.histories).conversationId).toBe(OTHER);

    // 前の会話の、履歴の応答も、捨てる。
    chat.openConversation('bob');
    last(transport.histories).response.reply(ok({ messages: [message(1, { conversationId: OTHER })], hasMore: false }));
    last(transport.finds).response.reply(ok(null));
    await settle();
    expect(conversation()).toMatchObject({ status: 'open', partner: { name: 'Bob' }, messages: [] });
  });
});

describe('届いたメッセージ(MSG-14、MSG-19)', () => {
  it('開いている会話のメッセージを示し、開いていない会話のメッセージは、示さない', async () => {
    await openEstablished([message(1)]);
    deliver(message(2));
    deliver(message(7, { conversationId: OTHER }));
    await settle();
    expect(positions()).toEqual([1, 2]);
    // 会話の識別子が分かっている間は、求め直さない。
    expect(transport.finds).toHaveLength(1);
  });

  it('会話を開いていない間に届いたメッセージは、何も起こさない', async () => {
    await connectAsAlice();
    deliver(message(1));
    await settle();
    expect(chat.getState().conversation).toBeNull();
    expect(transport.finds).toHaveLength(0);
  });

  it.each([
    ['相手', 'bob'],
    ['自分', 'alice'],
  ])('成立していない会話に、%sが送った、最初のメッセージが届くと、示す', async (_label, senderId) => {
    await openEmpty();
    deliver(message(1, { senderId }));
    await settle();
    // 届いた内容からは、開いている会話のものかを、見分けられない。会話を求め直す。
    expect(transport.finds).toHaveLength(2);
    expect(last(transport.finds)).toMatchObject({ user: 'alice', partner: 'bob' });

    last(transport.finds).response.reply(ok(CONV));
    await settle();
    expect(last(transport.histories)).toMatchObject({ conversationId: CONV, before: null });
    last(transport.histories).response.reply(ok({ messages: [message(1, { senderId })], hasMore: false }));
    await settle();
    expect(conversation()).toMatchObject({ status: 'open', hasMore: false, historyLost: false });
    expect(conversation().messages).toEqual([message(1, { senderId })]);
  });

  it('成立していない会話を開いている間に、ほかの会話のメッセージが届いても、示さない', async () => {
    await openEmpty();
    deliver(message(1, { conversationId: OTHER, senderId: 'carol' }));
    await settle();
    last(transport.finds).response.reply(ok(null));
    await settle();
    expect(conversation()).toMatchObject({ status: 'open', messages: [], historyLost: false });
    expect(transport.finds).toHaveLength(2);
    expect(transport.histories).toHaveLength(0);
  });

  it('求め直している間に届いた場合は、応答が、成立していないことを示しても、もう1度、求め直す', async () => {
    await openEmpty();
    deliver(message(1, { conversationId: OTHER, senderId: 'carol' }));
    await settle();
    expect(transport.finds).toHaveLength(2);

    // 求め直しの応答を待つ間に、相手の、最初のメッセージが届く。応答は、それより前の、成立していない状態を示す。
    deliver(message(1));
    await settle();
    expect(transport.finds).toHaveLength(2);
    last(transport.finds).response.reply(ok(null));
    await settle();
    expect(transport.finds).toHaveLength(3);

    last(transport.finds).response.reply(ok(CONV));
    await settle();
    last(transport.histories).response.reply(ok({ messages: [message(1)], hasMore: false }));
    await settle();
    expect(positions()).toEqual([1]);

    // 間に届いていなければ、求め直さない。
    expect(transport.finds).toHaveLength(3);
  });

  it('会話を開く時の、会話を求める応答を待つ間に届いた場合も、求め直す', async () => {
    await connectAsAlice();
    chat.openConversation('bob');
    deliver(message(1));
    await settle();
    expect(transport.finds).toHaveLength(1);

    last(transport.finds).response.reply(ok(null));
    await settle();
    expect(conversation().status).toBe('open');
    expect(transport.finds).toHaveLength(2);

    last(transport.finds).response.reply(ok(CONV));
    await settle();
    last(transport.histories).response.reply(ok({ messages: [message(1)], hasMore: false }));
    await settle();
    expect(positions()).toEqual([1]);
  });

  it('履歴の応答を待つ間に届いたメッセージを、欠かさない', async () => {
    await connectAsAlice();
    chat.openConversation('bob');
    last(transport.finds).response.reply(ok(CONV));
    await settle();

    // 履歴の応答は、このメッセージが保管される前の姿である。
    deliver(message(3));
    await settle();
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
    await settle();
    expect(positions()).toEqual([2, 3, 4, 5]);
  });

  it.each([
    ['拒否', rejected('not_found')],
    ['失敗', { kind: 'failed' } as const],
    ['到達できない', { kind: 'unreachable' } as const],
  ])('求め直しが、完了しなかった場合(%s)は、符号に依らず、取得できなかったことを示す', async (_label, result) => {
    await openEmpty();
    deliver(message(1));
    await settle();
    last(transport.finds).response.reply(result);
    await settle();
    expect(conversation()).toMatchObject({ status: 'open', historyLost: true, notice: null, sendNotice: null });
  });

  it('求め直しの応答が、10秒のうちに届かない場合も、取得できなかったことを示す。会話を開き直すまで、保つ', async () => {
    await openEmpty();
    deliver(message(1));
    await vi.advanceTimersByTimeAsync(10_000);
    expect(conversation()).toMatchObject({ status: 'open', historyLost: true });

    // 次に届いたメッセージで、求め直しが完了しても、表示は、保つ。
    deliver(message(2));
    await settle();
    last(transport.finds).response.reply(ok(CONV));
    await settle();
    last(transport.histories).response.reply(ok({ messages: [message(1), message(2)], hasMore: false }));
    await settle();
    expect(positions()).toEqual([1, 2]);
    expect(conversation().historyLost).toBe(true);

    chat.openConversation('bob');
    expect(conversation().historyLost).toBe(false);
  });

  it.each([
    ['拒否', rejected('not_found')],
    ['失敗', { kind: 'failed' } as const],
  ])('求め直しで、識別子が分かった時の、履歴の取得が、完了しなかった場合(%s)は、取得できなかったことを示す', async (_label, result) => {
    await openEmpty();
    deliver(message(1));
    await settle();
    last(transport.finds).response.reply(ok(CONV));
    await settle();
    last(transport.histories).response.reply(result);
    await settle();
    expect(conversation()).toMatchObject({ status: 'open', historyLost: true, notice: null, messages: [] });

    // 以後に届いた、その会話のメッセージは、示す。
    deliver(message(2));
    await settle();
    expect(positions()).toEqual([2]);
  });
});

describe('送信(MSG-05、MSG-07、MSG-08)', () => {
  it('会話の識別子が、分かっていれば、会話を指定する形で送り、完了したメッセージを示して、入力欄を空にする', async () => {
    await openEstablished([message(1)]);
    chat.setDraft('こんにちは');
    chat.send();
    expect(last(transport.sends)).toMatchObject({
      user: 'alice',
      target: { conversationId: CONV },
      sendId: 'send-1',
      body: 'こんにちは',
    });
    // 完了を示されるまでは、メッセージを示さない。
    expect(conversation()).toMatchObject({ sending: true, draft: 'こんにちは' });
    expect(positions()).toEqual([1]);

    last(transport.sends).response.reply(ok(message(2, { senderId: 'alice', body: 'こんにちは' })));
    await settle();
    expect(conversation()).toMatchObject({ sending: false, draft: '', sendNotice: null });
    expect(positions()).toEqual([1, 2]);
  });

  it('会話の識別子が、分かっていなければ、相手を指定する形で送り、完了で分かった識別子を採って、履歴を求める', async () => {
    await openEmpty();
    chat.setDraft('最初');
    chat.send();
    expect(last(transport.sends).target).toEqual({ partnerId: 'bob' });

    last(transport.sends).response.reply(ok(message(1, { senderId: 'alice', body: '最初' })));
    await settle();
    expect(positions()).toEqual([1]);
    expect(conversation().draft).toBe('');
    expect(last(transport.histories)).toMatchObject({ user: 'alice', conversationId: CONV, before: null });

    // 行き違いで、相手のメッセージが、先に保管されていた場合も、履歴で示す。
    last(transport.histories).response.reply(
      ok({ messages: [message(1, { senderId: 'alice', body: '最初' })], hasMore: false }),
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
    last(transport.sends).response.reply(ok(message(2, { senderId: 'alice', body: '最初' })));
    await settle();
    last(transport.histories).response.reply(rejected('not_found'));
    await settle();
    expect(conversation()).toMatchObject({ status: 'open', historyLost: true, notice: null, sendNotice: null });
    expect(positions()).toEqual([2]);
  });

  it('求め直しの応答を待つ間に、送信の完了で、識別子が分かった場合は、求め直しが完了しなくても、取得できなかったとは示さない', async () => {
    await openEmpty();
    deliver(message(1, { conversationId: OTHER, senderId: 'carol' }));
    await settle();
    expect(transport.finds).toHaveLength(2);

    chat.setDraft('最初');
    chat.send();
    last(transport.sends).response.reply(ok(message(1, { senderId: 'alice', body: '最初' })));
    await settle();
    last(transport.histories).response.reply(
      ok({ messages: [message(1, { senderId: 'alice', body: '最初' })], hasMore: false }),
    );
    await settle();

    // 履歴は、取得できている。先の求め直しの結果は、要らない。
    last(transport.finds).response.reply({ kind: 'failed' });
    await settle();
    expect(conversation()).toMatchObject({ status: 'open', hasMore: false, historyLost: false });
    expect(positions()).toEqual([1]);
  });

  it('完了と配信の、どちらが先でも、1回だけ示す(MSG-19)', async () => {
    await openEstablished([message(1)]);
    const sent = message(2, { senderId: 'alice', body: 'A' });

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
    const next = message(3, { senderId: 'alice', body: 'B' });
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
    ['unknown_user', 'unknownUser'],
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
    last(transport.sends).response.reply(ok(message(2, { senderId: 'alice', body: '本文' })));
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

    const sent = message(2, { senderId: 'alice', body: '本文' });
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

    chat.openConversation('carol');
    expect(conversation()).toMatchObject({ draft: '', sendNotice: null });
    last(transport.finds).response.reply(ok(null));
    await settle();
    chat.setDraft('本文');
    chat.send();
    expect(last(transport.sends)).toMatchObject({ target: { partnerId: 'carol' }, sendId: 'send-2' });
  });

  it('応答を待つ間に、会話を開き直すと、前の会話の、送信の結果を捨てる', async () => {
    await openEstablished();
    chat.setDraft('本文');
    chat.send();
    const first = last(transport.sends);

    chat.openConversation('carol');
    last(transport.finds).response.reply(ok(null));
    await settle();
    first.response.reply(ok(message(2, { senderId: 'alice', body: '本文' })));
    await settle();
    expect(conversation()).toMatchObject({ partner: { name: 'Carol' }, messages: [], sending: false });
    expect(transport.histories).toHaveLength(1);
  });
});

describe('過去へ遡る(MSG-15、MSG-17)', () => {
  it('示しているうちの、最も古いメッセージの順序を、起点として、続きを求める', async () => {
    await openEstablished([message(51), message(52)], true);
    chat.loadOlder();
    expect(conversation().loadingOlder).toBe(true);
    expect(last(transport.histories)).toMatchObject({ user: 'alice', conversationId: CONV, before: 51 });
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
    const unsubscribe = chat.subscribe((state) => seen.push(state.connecting));
    chat.selectUser('alice');
    last(transport.streams).opened.reply(ok(undefined));
    await settle();
    expect(seen).toEqual([true, false]);

    unsubscribe();
    chat.openConversation('bob');
    expect(seen).toHaveLength(2);
  });
});
