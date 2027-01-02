import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { createConnection, type Connection, type Recovery } from './connection';
import { alice, bob, delivery, FakeTransport, last, message, ok, rejected, settle, type FakeStream } from './testing';
import type { Delivery, Profile, Result } from './types';

// 配信の接続を扱う、状態と手順のテスト。通信と、会話の状態を、偽の実装に替え、時計を進める(ADR-0006「テストの割り当て」)。
// ログインしている利用者は、Alice である。

// FakeRecovery は、求められた操作を、順に覚える。復帰の取得は、テストが決めた時点で終える。
class FakeRecovery implements Recovery {
  calls: string[] = [];
  received: Delivery[] = [];
  private settled: ((complete: boolean) => void)[] = [];

  prepare(onSettled: (complete: boolean) => void): void {
    this.calls.push('prepare');
    this.settled.push(onSettled);
  }

  commit(): void {
    this.calls.push('commit');
  }

  cancel(): void {
    this.calls.push('cancel');
  }

  receive(item: Delivery): void {
    this.calls.push(item.kind === 'message' ? `receive ${item.message.position}` : 'receive presence');
    this.received.push(item);
  }

  // 最後に求められた、復帰の取得を終える。
  settle(complete: boolean): void {
    last(this.settled)(complete);
  }

  count(call: string): number {
    return this.calls.filter((item) => item === call).length;
  }
}

let transport: FakeTransport;
let recovery: FakeRecovery;
let connection: Connection;
// opened は、最初の接続の結果、changes は、切れていることを示すかどうかの知らせ、ended は、ログインを求める知らせの回数。
let opened: boolean[];
let changes: boolean[];
let ended: number;

beforeEach(() => {
  vi.useFakeTimers();
  transport = new FakeTransport();
  recovery = new FakeRecovery();
  opened = [];
  changes = [];
  ended = 0;
  connection = createConnection({
    transport,
    meId: alice.id,
    recovery,
    onChange: (disconnected) => {
      changes.push(disconnected);
      recovery.calls.push(`change ${disconnected}`);
    },
    onSessionEnded: () => {
      ended += 1;
    },
  });
});

afterEach(() => {
  vi.useRealTimers();
});

function advance(ms: number): Promise<unknown> {
  return vi.advanceTimersByTimeAsync(ms);
}

function stream(): FakeStream {
  return last(transport.streams);
}

// 今の接続が、成り立つ。
async function accept(): Promise<void> {
  stream().opened.reply(ok(null));
  await settle();
}

// 最初の接続が、成り立った状態にする。
async function start(): Promise<void> {
  connection.start((result) => opened.push(result));
  await accept();
}

// 接続が閉じて、切れた状態にする。
async function startAndLose(): Promise<void> {
  await start();
  stream().disconnect();
}

// 次の試みまで、ms だけ待つと、その直前には、試みず、その時点で、試みることを確かめる。
async function expectAttemptAfter(ms: number): Promise<void> {
  const before = transport.streams.length;
  await advance(ms - 1);
  expect(transport.streams).toHaveLength(before);
  await advance(1);
  expect(transport.streams).toHaveLength(before + 1);
}

// 最初の試みで、接続が成り立ち、復帰の取得を求めた状態にする。
async function attemptAccepted(): Promise<void> {
  await startAndLose();
  await advance(1_000);
  await accept();
}

// 確かめる要求の応答が届く。
async function verified(result: Result<Profile>): Promise<void> {
  last(transport.currentUsers).response.reply(result);
  await settle();
}

// 今の試みの接続が成り立ち、復帰を終える。
async function recover(): Promise<void> {
  await accept();
  recovery.settle(true);
  await verified(ok(alice));
}

// 今の試みが、到達できないことで、復帰に至らない。
async function failUnreachable(): Promise<void> {
  stream().opened.reply({ kind: 'unreachable' });
  await settle();
  await verified({ kind: 'unreachable' });
}

describe('最初の接続', () => {
  it('成り立つと、知らせる。届いた内容を、届いた時に渡し、確かめる要求も、復帰の取得も、送らない', async () => {
    await start();
    expect(opened).toEqual([true]);
    stream().deliver(delivery(message(1)));
    expect(recovery.calls).toEqual(['receive 1']);
    expect(transport.currentUsers).toHaveLength(0);
    expect(changes).toEqual([]);
  });

  it.each(['disconnect', 'endSession'] as const)(
    '成り立つ前に閉じた場合(%s)は、成り立たなかったことだけを知らせ、試みない',
    async (how) => {
      connection.start((result) => opened.push(result));
      stream()[how]();
      await settle();
      expect(opened).toEqual([false]);
      expect(stream().closed).toBe(true);
      await advance(120_000);
      expect(transport.streams).toHaveLength(1);
      expect(changes).toEqual([]);
      expect(ended).toBe(0);
    },
  );

  it('10秒のうちに成り立たない場合も、同じである。後から成り立っても、知らせない(CMN-08)', async () => {
    connection.start((result) => opened.push(result));
    await advance(10_000);
    expect(opened).toEqual([false]);
    expect(stream().closed).toBe(true);
    await accept();
    await advance(120_000);
    expect(opened).toEqual([false]);
    expect(transport.streams).toHaveLength(1);
    expect(changes).toEqual([]);
  });
});

describe('切れたことの検知(RCN-01)', () => {
  it('接続が閉じると、すぐに、切れていることを示し、接続を捨てる', async () => {
    await startAndLose();
    expect(changes).toEqual([true]);
    expect(stream().closed).toBe(true);
  });

  it('何も受け取らない時間が、25秒に達すると、示し、接続を閉じる', async () => {
    await start();
    await advance(24_999);
    expect(changes).toEqual([]);
    expect(stream().closed).toBe(false);
    await advance(1);
    expect(changes).toEqual([true]);
    expect(stream().closed).toBe(true);
  });

  it.each([
    ['合図', () => stream().beat()],
    ['配信', () => stream().deliver(delivery(message(1)))],
  ])('%s だけを受け取っても、時間を、計り直す', async (_label, receive) => {
    await start();
    for (let i = 0; i < 3; i += 1) {
      await advance(24_999);
      receive();
    }
    await advance(24_999);
    expect(changes).toEqual([]);
    await advance(1);
    expect(changes).toEqual([true]);
  });

  it('ログイン状態の終わりを示す閉じ方では、示さずに、ログインを求める。試みない(AUTH-26)', async () => {
    await start();
    stream().endSession();
    expect(ended).toBe(1);
    expect(stream().closed).toBe(true);
    await advance(120_000);
    expect(changes).toEqual([]);
    expect(transport.streams).toHaveLength(1);
  });

  it('捨てた接続に、後から届いた知らせを、扱わない', async () => {
    await start();
    const old = stream();
    await advance(25_000);
    old.beat();
    old.deliver(delivery(message(1)));
    old.disconnect();
    old.endSession();
    expect(recovery.received).toEqual([]);
    expect(changes).toEqual([true]);
    expect(ended).toBe(0);

    // 試みの間と、復帰の後も、同じである。
    await advance(1_000);
    await accept();
    old.deliver(delivery(message(2)));
    old.disconnect();
    recovery.settle(true);
    await verified(ok(alice));
    old.deliver(delivery(message(3)));
    old.disconnect();
    old.endSession();
    expect(recovery.received).toEqual([]);
    expect(changes).toEqual([true, false]);
    expect(ended).toBe(0);
    expect(stream().closed).toBe(false);
  });
});

describe('再接続の試み(RCN-02)', () => {
  it('1回目は、切れたことを知った時点から、1秒後に行う', async () => {
    await startAndLose();
    await expectAttemptAfter(1_000);
  });

  it('復帰に至らないと分かった時点から、2、4、8、16、30、30秒待って、試み続ける。その間、示し続ける', async () => {
    await startAndLose();
    await advance(1_000);
    for (const seconds of [2, 4, 8, 16, 30, 30, 30]) {
      // 至らないと分かるまでの時間を、待つ時間に含めない。
      await advance(3_000);
      await failUnreachable();
      await expectAttemptAfter(seconds * 1_000);
    }
    expect(changes).toEqual([true]);
  });

  it('試みの結果を待つ間は、次の試みを、重ねない', async () => {
    await startAndLose();
    await advance(1_000);
    // 接続の応答を待つ時間と、確かめる要求の応答を待つ時間(CMN-08)の、直前まで。
    await advance(19_999);
    expect(transport.streams).toHaveLength(2);
    expect(transport.currentUsers).toHaveLength(1);
    await advance(1);
    await expectAttemptAfter(2_000);
  });

  it('復帰を終えた後に、再び切れた場合は、1回目から数える', async () => {
    await startAndLose();
    await advance(1_000);
    await failUnreachable();
    await advance(2_000);
    await failUnreachable();
    await advance(4_000);
    await recover();
    expect(changes).toEqual([true, false]);

    stream().disconnect();
    expect(changes).toEqual([true, false, true]);
    await expectAttemptAfter(1_000);
    await failUnreachable();
    await expectAttemptAfter(2_000);
  });
});

describe('復帰(RCN-03)', () => {
  it('接続が成り立った後に、取得を求め、取得と、確かめを終えるまで、示し続け、届いた内容を、渡さない', async () => {
    await startAndLose();
    await advance(1_000);
    expect(recovery.count('prepare')).toBe(0);
    await accept();
    expect(recovery.count('prepare')).toBe(1);
    stream().deliver(delivery(message(1)));
    // 確かめる要求は、取得の応答を、すべて得た後に送る(ADR-0019)。
    expect(transport.currentUsers).toHaveLength(0);

    recovery.settle(true);
    expect(transport.currentUsers).toHaveLength(1);
    stream().deliver(delivery(message(2)));
    await settle();
    expect(changes).toEqual([true]);
    expect(recovery.calls).toEqual(['change true', 'prepare']);

    // 取得の結果に替えた後に、持っていた内容を、届いた順に渡し、表示をやめる。
    await verified(ok(alice));
    expect(recovery.calls).toEqual(['change true', 'prepare', 'commit', 'receive 1', 'receive 2', 'change false']);

    // 以後は、届いた時に渡す。
    stream().deliver(delivery(message(3)));
    expect(last(recovery.calls)).toBe('receive 3');
  });

  it('復帰した接続も、切れたことを知る', async () => {
    await startAndLose();
    await advance(1_000);
    await recover();
    await advance(24_999);
    expect(changes).toEqual([true, false]);
    await advance(1);
    expect(changes).toEqual([true, false, true]);
  });
});

describe('復帰に至らない試み(RCN-04)', () => {
  // 接続を閉じ、取得の結果と、持っていた内容を捨て、示し続けたまま、2回目の試みを待つことを確かめる。
  async function expectGivenUp(attempted: FakeStream): Promise<void> {
    expect(attempted.closed).toBe(true);
    expect(recovery.count('cancel')).toBe(1);
    await expectAttemptAfter(2_000);
    expect(recovery.count('commit')).toBe(0);
    expect(recovery.received).toEqual([]);
    expect(changes).toEqual([true]);
    expect(ended).toBe(0);
  }

  it('接続が成り立たず、確かめる要求が、同じ利用者を示す場合', async () => {
    await startAndLose();
    await advance(1_000);
    stream().disconnect();
    await settle();
    expect(transport.currentUsers).toHaveLength(1);
    await verified(ok(alice));
    expect(recovery.count('prepare')).toBe(0);
    await expectGivenUp(stream());
  });

  it('接続が、10秒のうちに成り立たない場合。後から成り立っても、取得を求めない', async () => {
    await startAndLose();
    await advance(1_000);
    await advance(9_999);
    expect(transport.currentUsers).toHaveLength(0);
    await advance(1);
    expect(transport.currentUsers).toHaveLength(1);
    expect(stream().closed).toBe(true);
    await accept();
    await verified(ok(alice));
    expect(recovery.count('prepare')).toBe(0);
    await expectGivenUp(stream());
  });

  it('取得が、完了しない場合。確かめる要求を、送らない', async () => {
    await attemptAccepted();
    stream().deliver(delivery(message(1)));
    recovery.settle(false);
    expect(transport.currentUsers).toHaveLength(0);
    await expectGivenUp(stream());
  });

  it.each([
    ['取得の応答を待つ間に、閉じた', false, 'close'],
    ['取得の応答を待つ間に、25秒、何も受け取らなかった', false, 'silence'],
    ['確かめる要求の応答を待つ間に、閉じた', true, 'close'],
    ['確かめる要求の応答を待つ間に、25秒、何も受け取らなかった', true, 'silence'],
  ] as const)('%s場合。後から届いた応答を、捨てる', async (_label, verifying, how) => {
    await attemptAccepted();
    const attempted = stream();
    attempted.deliver(delivery(message(1)));
    if (how === 'silence') await advance(24_999);
    if (verifying) recovery.settle(true);
    expect(attempted.closed).toBe(false);
    if (how === 'silence') await advance(1);
    else attempted.disconnect();

    if (verifying) await verified(ok(alice));
    else recovery.settle(true);
    await settle();
    expect(transport.currentUsers).toHaveLength(verifying ? 1 : 0);
    await expectGivenUp(attempted);
  });

  it('試みの間も、合図を受け取れば、時間を計り直す', async () => {
    await attemptAccepted();
    await advance(24_999);
    stream().beat();
    await advance(24_999);
    expect(stream().closed).toBe(false);
  });
});

describe('確かめる要求の結果(ADR-0019、RCN-05、RCN-06)', () => {
  // established が true の場合は、接続が成り立ち、取得を終えている。
  async function untilVerify(established: boolean): Promise<void> {
    if (established) {
      await attemptAccepted();
      stream().deliver(delivery(message(1)));
      recovery.settle(true);
      return;
    }
    await startAndLose();
    await advance(1_000);
    stream().opened.reply({ kind: 'unreachable' });
    await settle();
  }

  it.each([
    ['ログイン状態が無効であり、接続が成り立たなかった(RCN-05)', false, rejected('login_required')],
    ['ログイン状態が無効であり、接続が成り立った(RCN-05)', true, rejected('login_required')],
    ['別の利用者であり、接続が成り立たなかった(RCN-06)', false, ok(bob)],
    ['別の利用者であり、接続が成り立った(RCN-06)', true, ok(bob)],
  ])('%s場合は、ログインを求め、何も渡さず、以後、試みない', async (_label, established, result) => {
    await untilVerify(established);
    await verified(result);
    expect(ended).toBe(1);
    expect(stream().closed).toBe(true);
    expect(recovery.count('commit')).toBe(0);
    expect(recovery.count('cancel')).toBe(1);
    expect(recovery.received).toEqual([]);

    await advance(120_000);
    expect(transport.streams).toHaveLength(2);
    expect(changes).toEqual([true]);
    expect(ended).toBe(1);
  });

  it('同じ利用者であれば、プロフィールが変わっていても、復帰する', async () => {
    await untilVerify(true);
    await verified(ok({ ...alice, handle: 'alice2' }));
    expect(changes).toEqual([true, false]);
    expect(ended).toBe(0);
  });

  it.each([
    ['失敗', false, { kind: 'failed' }],
    ['失敗', true, { kind: 'failed' }],
    ['到達できない', false, { kind: 'unreachable' }],
    ['到達できない', true, { kind: 'unreachable' }],
    ['応答を待つ時間', false, null],
    ['応答を待つ時間', true, null],
  ] as const)('完了しない(%s。接続が成り立ったか: %s)場合は、復帰に至らない試みとする', async (_label, established, result) => {
    await untilVerify(established);
    if (result === null) await advance(10_000);
    else await verified(result);
    expect(stream().closed).toBe(true);
    expect(recovery.count('cancel')).toBe(1);
    await expectAttemptAfter(2_000);
    expect(recovery.count('commit')).toBe(0);
    expect(recovery.received).toEqual([]);
    expect(changes).toEqual([true]);
    expect(ended).toBe(0);
  });

  it('試みの接続が、ログイン状態の終わりを示して閉じた場合は、ログインを求める', async () => {
    await attemptAccepted();
    stream().endSession();
    expect(ended).toBe(1);
    await advance(120_000);
    expect(transport.streams).toHaveLength(2);
  });
});

describe('閉じる', () => {
  // 閉じた後に、応答と知らせが届き、時間が過ぎても、何も呼ばず、何も送らない。
  async function expectSilent(): Promise<void> {
    connection.close();
    expect(stream().closed).toBe(true);
    const sent = [transport.streams.length, transport.currentUsers.length];
    const before = { calls: [...recovery.calls], changes: [...changes], opened: [...opened] };
    stream().opened.reply(ok(null));
    for (const { response } of transport.currentUsers) response.reply(rejected('login_required'));
    stream().deliver(delivery(message(9)));
    stream().endSession();
    await advance(120_000);
    expect([transport.streams.length, transport.currentUsers.length]).toEqual(sent);
    expect({ calls: recovery.calls, changes, opened }).toEqual(before);
    expect(ended).toBe(0);
  }

  it('最初の接続を、待つ間', async () => {
    connection.start((result) => opened.push(result));
    await expectSilent();
  });

  it('接続が、成り立っている間', async () => {
    await start();
    await expectSilent();
  });

  it('次の試みを、待つ間', async () => {
    await startAndLose();
    await expectSilent();
  });

  it('試みの接続を、待つ間', async () => {
    await startAndLose();
    await advance(1_000);
    await expectSilent();
  });

  it('復帰の取得を、待つ間', async () => {
    await attemptAccepted();
    await expectSilent();
  });

  it('確かめる要求の応答を、待つ間', async () => {
    await attemptAccepted();
    recovery.settle(true);
    await expectSilent();
  });
});
