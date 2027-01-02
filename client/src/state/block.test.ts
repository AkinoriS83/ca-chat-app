import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { createChat, type BlockedState, type Chat, type ConversationState } from './chat';
import {
  alice,
  bob,
  carol,
  CONV,
  delivery,
  FakeTransport,
  found,
  last,
  listed,
  message,
  ok,
  OTHER,
  presenceChange,
  rejected,
  sendIds,
  settle,
  unnamed,
} from './testing';
import type { ListedConversation, Partner, Profile, Result } from './types';

// ブロックを扱う、状態と手順のテスト。通信を、偽の実装に替え、時計を進める(ADR-0006「テストの割り当て」)。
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

const online = { online: true, revision: 5 };

function conversation(): ConversationState {
  const current = chat.getState().conversation;
  if (current === null) throw new Error('会話を、開いていない');
  return current;
}

function blockedList(): BlockedState {
  const current = chat.getState().blocked;
  if (current === null) throw new Error('ブロックしている相手の一覧を、開いていない');
  return current;
}

function blockedIds(): string[] {
  return blockedList().partners.map(({ partner }) => partner.id);
}

// 相手を特定して、会話を開く。成立している会話では、履歴の応答も届く。
async function find(partner: Profile, conversationId: string | null, blocking = false): Promise<void> {
  chat.setHandle(partner.handle);
  chat.find();
  last(transport.finds).response.reply(ok(found(partner, conversationId, blocking)));
  await settle();
  if (conversationId === null) return;
  last(transport.histories).response.reply(ok({ messages: [message(1, { conversationId })], hasMore: false }));
  await settle();
}

// 一覧の、最初の取得が、完了した状態にする。
async function loadList(...conversations: ListedConversation[]): Promise<void> {
  chat.loadList();
  last(transport.lists).response.reply(ok({ conversations, next: null }));
  await settle();
}

// 一覧にある、Bob との会話を、開いた状態にする。Bob は、オンラインである。
async function openBob(): Promise<void> {
  await loadList(listed(bob, 2, online), listed(carol, 1));
  await find(bob, CONV);
}

async function block(result: Result<null> = ok(null)): Promise<void> {
  chat.block();
  last(transport.blocks).response.reply(result);
  await settle();
}

async function unblock(result: Result<null> = ok(null)): Promise<void> {
  chat.unblock();
  last(transport.unblocks).response.reply(result);
  await settle();
}

// ブロックしている相手の一覧を開き、応答が届く。
async function openBlocked(partners: Partner[], next: string | null = null): Promise<void> {
  chat.openBlocked();
  last(transport.blockedLists).response.reply(ok({ partners, next }));
  await settle();
}

async function send(body: string, result: Result<never>): Promise<void> {
  chat.setDraft(body);
  chat.send();
  last(transport.sends).response.reply(result);
  await settle();
}

describe('ブロックする(BLK-01〜05)', () => {
  it('成立している会話では、会話の識別子を指定して求め、完了すると、ブロックしている相手として示す', async () => {
    await openBob();
    expect(conversation()).toMatchObject({ blocking: false, blockChanging: false, presence: 'online' });
    chat.block();
    expect(last(transport.blocks).target).toEqual({ conversationId: CONV });
    // 完了を示されるまでは、示さない。応答を待つ間は、重ねて求めない。
    expect(conversation()).toMatchObject({ blocking: false, blockChanging: true });
    chat.block();
    chat.unblock();
    expect(transport.blocks).toHaveLength(1);
    expect(transport.unblocks).toHaveLength(0);

    last(transport.blocks).response.reply(ok(null));
    await settle();
    expect(conversation()).toMatchObject({ blocking: true, blockChanging: false, blockNotice: null });
    // 会話の一覧と、履歴は、変わらない。
    expect(chat.getState().list.conversations).toHaveLength(2);
    expect(conversation().messages).toHaveLength(1);
  });

  it('成立していない会話では、識別名と、相手を識別する値の、両方を指定して求める', async () => {
    await find(bob, null);
    await block();
    expect(last(transport.blocks).target).toEqual({ partner: bob.handle, partnerId: bob.id });
    expect(conversation().blocking).toBe(true);
  });

  it('会話を開いていない場合と、既に、ブロックしている相手として示している場合は、求めない', async () => {
    chat.block();
    await find(bob, CONV, true);
    chat.block();
    expect(transport.blocks).toHaveLength(0);
  });

  it.each([
    [rejected('rate_limited'), 'tryLater'],
    [rejected('invalid_input'), 'blockRejected'],
    [rejected('partner_is_self'), 'partnerIsSelf'],
    [rejected('not_found'), 'partnerNotFound'],
    [rejected('forbidden'), 'incomplete'],
    [{ kind: 'failed' } as const, 'incomplete'],
    [{ kind: 'unreachable' } as const, 'incomplete'],
  ])('完了しなかった場合は、理由を示し、ブロックしている相手として示さない。やり直せる(%#)', async (result, notice) => {
    await openBob();
    await block(result);
    expect(conversation()).toMatchObject({
      blocking: false,
      blockChanging: false,
      blockNotice: notice,
      presence: 'online',
    });
    chat.block();
    expect(transport.blocks).toHaveLength(2);
    expect(conversation()).toMatchObject({ blockChanging: true, blockNotice: null });
  });

  it('10秒のうちに、応答が届かない場合も、同じである。後に届いた応答で、表示を変えない(CMN-08)', async () => {
    await openBob();
    chat.block();
    await vi.advanceTimersByTimeAsync(10_000);
    last(transport.blocks).response.reply(ok(null));
    await settle();
    expect(conversation()).toMatchObject({ blocking: false, blockChanging: false, blockNotice: 'incomplete' });
  });

  it('応答を待つ間に、別の会話を開くと、結果は、相手の状態に反映するが、完了しなかったことは、示さない', async () => {
    await openBob();
    chat.block();
    await find(carol, null);
    last(transport.blocks).response.reply(ok(null));
    await settle();
    expect(conversation()).toMatchObject({ partner: carol, blocking: false });
    chat.openListed(CONV);
    expect(conversation()).toMatchObject({ partner: bob, blocking: true });

    chat.unblock();
    chat.openListed(OTHER);
    last(transport.unblocks).response.reply({ kind: 'failed' });
    await settle();
    expect(conversation().blockNotice).toBeNull();
    chat.openListed(CONV);
    expect(conversation()).toMatchObject({ blocking: true, blockNotice: null });
  });

  it('応答を待つのは、相手ごとである', async () => {
    await openBob();
    chat.block();
    await find(carol, null);
    expect(conversation().blockChanging).toBe(false);
    chat.block();
    expect(transport.blocks).toHaveLength(2);
  });
});

describe('ブロックを解除する(BLK-06、BLK-07)', () => {
  it.each([
    ['解除の完了', ok(null), null],
    ['ブロックしていないことによる拒否', rejected('not_found'), 'notBlocking'],
  ])('%sで、示すのをやめ、一覧から除き、一覧の1件分を取得し直す', async (_label, result, notice) => {
    await openBob();
    await block();
    await openBlocked([carol, bob]);
    chat.unblock();
    expect(last(transport.unblocks).partnerId).toBe(bob.id);
    expect(conversation()).toMatchObject({ blocking: true, blockChanging: true });
    expect(blockedList().partners).toEqual([
      { partner: carol, changing: false },
      { partner: bob, changing: true },
    ]);
    // どちらの箇所からも、重ねて求めない。
    chat.unblock();
    chat.unblockListed(bob.id);
    expect(transport.unblocks).toHaveLength(1);

    last(transport.unblocks).response.reply(result);
    await settle();
    expect(conversation()).toMatchObject({ blocking: false, blockChanging: false, blockNotice: notice, presence: null });
    expect(blockedIds()).toEqual([carol.id]);
    expect(transport.listed.map(({ conversationId }) => conversationId)).toEqual([CONV]);

    const renamed = { ...bob, displayName: '新しい Bob' };
    last(transport.listed).response.reply(ok(listed(renamed, 2, { online: true, revision: 9 })));
    await settle();
    expect(conversation()).toMatchObject({ partner: renamed, presence: 'online' });
    expect(chat.getState().list.conversations[0]).toMatchObject({ partner: renamed, presence: 'online' });
  });

  it.each([
    ['失敗', { kind: 'failed' } as const],
    ['拒否', rejected('not_found')],
  ])('1件分の取得が、完了しなかった場合(%s)は、プレゼンスを示さず、読み込めなかったことを、示さない', async (_label, result) => {
    // ほかの画面でブロックしたため、この画面は、ブロックしている相手として示しておらず、前のプレゼンスを示している。
    await openBob();
    await openBlocked([bob]);
    expect(conversation()).toMatchObject({ blocking: false, presence: 'online' });
    chat.unblockListed(bob.id);
    last(transport.unblocks).response.reply(ok(null));
    await settle();
    last(transport.listed).response.reply(result);
    await settle();
    expect(conversation().presence).toBeNull();
    expect(chat.getState().list).toMatchObject({ failed: false, loading: false });
    expect(chat.getState().list.conversations).toHaveLength(2);
    chat.retryList();
    expect(transport.listed).toHaveLength(1);

    // 次の変化が届くと、示す(BLK-09)。
    chat.receive(presenceChange(bob, true, 1));
    expect(conversation().presence).toBe('online');
  });

  it('相手との会話が、一覧になければ、取得し直さない', async () => {
    await find(bob, null, true);
    await unblock();
    expect(conversation().blocking).toBe(false);
    expect(transport.listed).toHaveLength(0);
  });

  it.each([
    [rejected('forbidden'), 'incomplete'],
    [{ kind: 'failed' } as const, 'incomplete'],
    [{ kind: 'unreachable' } as const, 'incomplete'],
  ])('ほかの理由で完了しなかった場合は、示し続ける。やり直せる(%#)', async (result, notice) => {
    await openBob();
    await block();
    await openBlocked([bob]);
    await unblock(result);
    expect(conversation()).toMatchObject({ blocking: true, blockChanging: false, blockNotice: notice });
    expect(blockedIds()).toEqual([bob.id]);
    // 操作を行っていない箇所には、示さない。
    expect(blockedList().notice).toBeNull();
    expect(transport.listed).toHaveLength(0);

    await unblock();
    expect(conversation()).toMatchObject({ blocking: false, blockNotice: null });
  });

  it('会話を開いていない場合と、ブロックしている相手として示していない場合は、求めない', async () => {
    chat.unblock();
    await openBob();
    chat.unblock();
    expect(transport.unblocks).toHaveLength(0);
  });
});

describe('ブロックしている相手としての表示(BLK-08)', () => {
  it('会話を求めた結果で、示し、やめる。成立していない会話でも、同じである', async () => {
    await find(bob, null, true);
    expect(conversation()).toMatchObject({ conversationId: null, blocking: true });
    await find(bob, null, false);
    expect(conversation().blocking).toBe(false);
  });

  it('一覧の応答で、開いている会話の表示が替わる', async () => {
    await find(bob, CONV);
    await loadList({ ...listed(bob, 1), partnerPresence: null, blocking: true });
    expect(conversation().blocking).toBe(true);
  });

  it('1件分の応答で、開いている会話の表示が替わる', async () => {
    await find(bob, CONV, true);
    chat.receive(delivery(message(2)));
    last(transport.listed).response.reply(ok(listed(bob, 1)));
    await settle();
    expect(conversation().blocking).toBe(false);
  });

  it('復帰で替えた一覧で、開いている会話の表示が替わる。替えるまでは、示さない(RCN-03)', async () => {
    await openBob();
    chat.prepare(() => {});
    last(transport.lists).response.reply(
      ok({ conversations: [{ ...listed(bob, 2), partnerPresence: null, blocking: true }], next: null }),
    );
    last(transport.histories).response.reply(ok({ messages: [message(1)], hasMore: false }));
    await settle();
    expect(conversation()).toMatchObject({ blocking: false, presence: 'online' });
    chat.commit();
    expect(conversation()).toMatchObject({ blocking: true, presence: null });
  });

  it('示すのは、その相手との会話だけである', async () => {
    await openBob();
    await block();
    await find(carol, null);
    expect(conversation().blocking).toBe(false);
  });
});

describe('ブロックの関係にある相手への送信(MSG-22、MSG-23)', () => {
  it('ブロックしていることによる拒否で、そのことを示し、本文を保つ。示している間は、送信せず、入力は、止めない', async () => {
    await openBob();
    await send('本文', rejected('blocking'));
    expect(conversation()).toMatchObject({
      sending: false,
      draft: '本文',
      sendNotice: 'sendBlocking',
      blocking: true,
      presence: null,
    });
    chat.send();
    expect(transport.sends).toHaveLength(1);
    expect(conversation().sending).toBe(false);
    chat.setDraft('書き換えた本文');
    expect(conversation().draft).toBe('書き換えた本文');
    chat.setDraft('本文');

    // 解除すると、送信できないことを、示さない。本文は残り、自動では、送らない。
    await unblock();
    expect(conversation()).toMatchObject({ draft: '本文', sendNotice: null, blocking: false });
    expect(transport.sends).toHaveLength(1);
    chat.send();
    expect(last(transport.sends)).toMatchObject({ sendId: 'send-1', body: '本文' });
  });

  it('解除で、ブロックしていなかったことを示した後に、ブロックしていることによって拒否されると、示すのをやめる', async () => {
    await openBob();
    await block();
    await unblock(rejected('not_found'));
    expect(conversation()).toMatchObject({ blocking: false, blockNotice: 'notBlocking' });
    await send('本文', rejected('blocking'));
    expect(conversation()).toMatchObject({ blocking: true, blockNotice: null, sendNotice: 'sendBlocking' });
  });

  it('別の会話を開いた後に届いた拒否でも、その相手を、ブロックしている相手として覚える', async () => {
    await openBob();
    chat.setDraft('本文');
    chat.send();
    chat.openListed(OTHER);
    last(transport.sends).response.reply(rejected('blocking'));
    await settle();
    expect(conversation()).toMatchObject({ partner: carol, blocking: false, sendNotice: null });
    chat.openListed(CONV);
    expect(conversation()).toMatchObject({ partner: bob, blocking: true });
  });

  it('相手からブロックされていることによる拒否は、送信できなかったことだけを示し、本文を保つ', async () => {
    await openBob();
    await send('本文', rejected('send_refused'));
    expect(conversation()).toMatchObject({ draft: '本文', sendNotice: 'sendRejected', blocking: false });
    chat.send();
    expect(transport.sends).toHaveLength(2);
  });
});

describe('識別名と、プレゼンスを、示されなかった相手(CNV-08、PRES-05)', () => {
  const hidden: ListedConversation = { ...listed(bob, 2), partner: unnamed(bob), partnerPresence: null };

  it('得ていた識別名と、プレゼンスを、一覧にも、開いている会話にも、示し続けない', async () => {
    await find(bob, CONV);
    chat.receive(presenceChange(bob, true, 5));
    expect(conversation()).toMatchObject({ partner: bob, presence: 'online' });
    await loadList(hidden);
    expect(conversation()).toMatchObject({ partner: unnamed(bob), presence: null, blocking: false });
    expect(chat.getState().list.conversations[0]).toMatchObject({ partner: unnamed(bob), presence: null });
  });

  it('1件分の応答が、示さなかった場合も、同じである', async () => {
    await find(bob, CONV);
    chat.receive(presenceChange(bob, true, 5));
    chat.receive(delivery(message(2)));
    last(transport.listed).response.reply(ok(hidden));
    await settle();
    expect(conversation()).toMatchObject({ partner: unnamed(bob), presence: null });
  });

  it('ブロックしている相手として示すと、値を捨て、示している間に届いた変化を、採らない', async () => {
    await openBob();
    await block();
    expect(conversation().presence).toBeNull();
    expect(chat.getState().list.conversations[0]?.presence).toBeNull();
    chat.receive(presenceChange(bob, true, 8));
    expect(conversation().presence).toBeNull();

    // 採らなかった変化は、解除の後にも、示さない。
    await unblock();
    expect(conversation().presence).toBeNull();
    // 解除の後に届いた変化は、示す。
    chat.receive(presenceChange(bob, true, 9));
    expect(conversation().presence).toBe('online');
  });
});

describe('ブロックしている相手の一覧(BLK-10、BLK-11)', () => {
  it('開くたびに、持っていたものを捨て、最初から求める', async () => {
    expect(chat.getState().blocked).toBeNull();
    chat.openBlocked();
    expect(transport.blockedLists.map(({ after }) => after)).toEqual([null]);
    expect(blockedList()).toEqual({ partners: [], loading: true, hasMore: null, failed: false, notice: null });
    last(transport.blockedLists).response.reply(ok({ partners: [bob, unnamed(carol)], next: 'next-1' }));
    await settle();
    expect(blockedList()).toEqual({
      partners: [
        { partner: bob, changing: false },
        { partner: unnamed(carol), changing: false },
      ],
      loading: false,
      hasMore: true,
      failed: false,
      notice: null,
    });

    chat.closeBlocked();
    expect(chat.getState().blocked).toBeNull();
    chat.openBlocked();
    expect(transport.blockedLists.map(({ after }) => after)).toEqual([null, null]);
    expect(blockedList()).toMatchObject({ partners: [], loading: true, hasMore: null });
  });

  it('続きを、応答が添えた値を指定して求め、後に加える。残っていなければ、求めない', async () => {
    await openBlocked([bob], 'next-1');
    chat.loadMoreBlocked();
    chat.loadMoreBlocked();
    expect(transport.blockedLists.map(({ after }) => after)).toEqual([null, 'next-1']);
    last(transport.blockedLists).response.reply(ok({ partners: [carol], next: null }));
    await settle();
    expect(blockedIds()).toEqual([bob.id, carol.id]);
    expect(blockedList().hasMore).toBe(false);
    chat.loadMoreBlocked();
    expect(transport.blockedLists).toHaveLength(2);
  });

  it('居ない場合は、0件と、残っていないことを示す', async () => {
    await openBlocked([]);
    expect(blockedList()).toMatchObject({ partners: [], hasMore: false, failed: false });
  });

  it.each([
    ['失敗', { kind: 'failed' } as const],
    ['到達できない', { kind: 'unreachable' } as const],
    ['入力の拒否', rejected('invalid_input')],
  ])('取得が、完了しなかった場合(%s)は、そのことを示し、取得済みの相手を、示し続ける', async (_label, result) => {
    chat.openBlocked();
    last(transport.blockedLists).response.reply(result);
    await settle();
    expect(blockedList()).toMatchObject({ partners: [], loading: false, hasMore: null, failed: true });
    chat.loadMoreBlocked();
    expect(transport.blockedLists).toHaveLength(1);

    // 最初の取得は、開き直して、やり直す。
    await openBlocked([bob], 'next-1');
    expect(blockedList().failed).toBe(false);
    chat.loadMoreBlocked();
    last(transport.blockedLists).response.reply(result);
    await settle();
    expect(blockedList()).toMatchObject({ loading: false, hasMore: true, failed: true });
    expect(blockedIds()).toEqual([bob.id]);

    // 続きは、同じ続きを、求め直せる。
    chat.loadMoreBlocked();
    expect(last(transport.blockedLists).after).toBe('next-1');
    last(transport.blockedLists).response.reply(ok({ partners: [carol], next: null }));
    await settle();
    expect(blockedList().failed).toBe(false);
    expect(blockedIds()).toEqual([bob.id, carol.id]);
  });

  it('前に開いた時の応答を、後から届いても、加えない', async () => {
    chat.openBlocked();
    const old = last(transport.blockedLists);
    chat.closeBlocked();
    old.response.reply(ok({ partners: [carol], next: 'late' }));
    await settle();
    expect(chat.getState().blocked).toBeNull();

    chat.openBlocked();
    const older = last(transport.blockedLists);
    await openBlocked([bob]);
    older.response.reply(ok({ partners: [carol], next: 'late' }));
    await settle();
    expect(blockedIds()).toEqual([bob.id]);
    expect(blockedList().hasMore).toBe(false);
  });

  it('示すのは、取得した時点の値であり、ほかの箇所の表示を、替えない。ほかの箇所で得た値でも、替わらない', async () => {
    await openBob();
    const renamed = { ...bob, handle: 'bob2', displayName: '新しい Bob' };
    await openBlocked([renamed]);
    expect(conversation()).toMatchObject({ partner: bob, blocking: false, presence: 'online' });
    expect(chat.getState().list.conversations[0]?.partner).toEqual(bob);
    await find(bob, CONV, true);
    expect(blockedList().partners[0]?.partner).toEqual(renamed);
  });

  it('一覧の相手を、会話を開かずに、解除できる。一覧が示していない相手は、解除しない', async () => {
    await openBlocked([bob, carol]);
    chat.unblockListed(alice.id);
    expect(transport.unblocks).toHaveLength(0);
    chat.unblockListed(carol.id);
    expect(last(transport.unblocks).partnerId).toBe(carol.id);
    last(transport.unblocks).response.reply(ok(null));
    await settle();
    expect(blockedIds()).toEqual([bob.id]);
    expect(chat.getState().conversation).toBeNull();
  });

  it('一覧から行った解除が、完了しなかったことは、一覧に示す。開き直した後に届いた結果は、示さない', async () => {
    await openBob();
    await openBlocked([bob]);
    chat.unblockListed(bob.id);
    last(transport.unblocks).response.reply({ kind: 'failed' });
    await settle();
    expect(blockedList()).toMatchObject({ notice: 'incomplete', partners: [{ partner: bob, changing: false }] });
    expect(conversation().blockNotice).toBeNull();

    chat.unblockListed(bob.id);
    expect(blockedList().notice).toBeNull();
    await openBlocked([bob]);
    last(transport.unblocks).response.reply({ kind: 'failed' });
    await settle();
    expect(blockedList()).toMatchObject({ notice: null, partners: [{ partner: bob, changing: false }] });
  });

  it('一覧の応答を待つ間に、解除した相手を、解除より前の姿の応答で、加えない', async () => {
    await openBob();
    await block();
    chat.openBlocked();
    await unblock();
    last(transport.blockedLists).response.reply(ok({ partners: [bob, carol], next: null }));
    await settle();
    expect(blockedIds()).toEqual([carol.id]);
  });

  it('使い終えると、持っている情報を捨て、応答を待っていた結果を、反映しない(AUTH-26)', async () => {
    await openBob();
    await openBlocked([carol]);
    chat.block();
    chat.close();
    last(transport.blocks).response.reply(ok(null));
    await settle();
    expect(chat.getState()).toMatchObject({ conversation: null, blocked: null });
  });
});
