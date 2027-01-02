// 状態と手順のテストが使う、偽の通信と、値(ADR-0006「テストの割り当て」)。配布物には、入らない。

import { vi } from 'vitest';

import type { Language, LanguageStore } from './language';
import type {
  BlockedPartners,
  ConversationList,
  Delivery,
  FoundConversation,
  History,
  ListedConversation,
  Message,
  Partner,
  PresenceValue,
  Profile,
  ProfilePatch,
  Registration,
  Result,
  SendTarget,
  Stream,
  StreamHandlers,
  Transport,
} from './types';

export interface Pending<T> {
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

// FakeStream は、偽の通信が開いた、配信の接続。知らせは、実際の通信と、同じ順で起こす。closed は、状態と手順が、閉じたことを示す。
// 閉じた後も、知らせを起こせる。捨てた接続から、後から届く場合を、確かめるためである。
export interface FakeStream {
  // opened の reply は、接続が成り立ったか、成り立たなかったことを起こす。
  opened: Pending<null>;
  // 配信として読み取れない内容(合図など)を受け取る。
  beat(): void;
  deliver(delivery: Delivery): void;
  // 接続が、閉じる。endSession は、ログイン状態の終わりを示す符号で、disconnect は、そのほかで、閉じる場合である。
  disconnect(): void;
  endSession(): void;
  closed: boolean;
}

function fakeStream(handlers: StreamHandlers): FakeStream {
  const opened = pending<null>();
  // end は、閉じたことを知らせ、続いて、成り立つ前であれば、成り立たなかったことを知らせる。
  function end(notify: () => void, result: Result<null> = { kind: 'unreachable' }): void {
    notify();
    opened.reply(result);
  }
  return {
    opened: {
      promise: opened.promise,
      reply(result) {
        if (result.kind === 'ok') opened.reply(result);
        else end(() => handlers.onClosed(), result);
      },
    },
    beat: () => handlers.onReceived(),
    deliver(delivery) {
      handlers.onReceived();
      handlers.onDelivery(delivery);
    },
    disconnect: () => end(() => handlers.onClosed()),
    endSession: () => end(() => handlers.onSessionEnded()),
    closed: false,
  };
}

export function ok<T>(value: T): Result<T> {
  return { kind: 'ok', value };
}

export function rejected(code: string): Result<never> {
  return { kind: 'rejected', code };
}

// FakeTransport は、要求を覚え、テストが決めた時点で、結果を返す。
export class FakeTransport implements Transport {
  currentUsers: { response: Pending<Profile> }[] = [];
  logins: { contact: string; secret: string; response: Pending<Profile> }[] = [];
  logouts: { response: Pending<null> }[] = [];
  applications: { contact: string; language: Language; response: Pending<null> }[] = [];
  registrations: { confirmation: string; input: Registration; response: Pending<null> }[] = [];
  resetApplications: { contact: string; language: Language; response: Pending<null> }[] = [];
  resets: { reset: string; secret: string; language: Language; response: Pending<null> }[] = [];
  changes: { current: string; next: string; response: Pending<null> }[] = [];
  edits: { patch: ProfilePatch; response: Pending<Profile> }[] = [];
  contactChanges: { current: string; contact: string; language: Language; response: Pending<null> }[] = [];
  confirmations: { change: string; response: Pending<null> }[] = [];
  streams: FakeStream[] = [];
  finds: { handle: string; response: Pending<FoundConversation> }[] = [];
  lists: { after: string | null; response: Pending<ConversationList> }[] = [];
  listed: { conversationId: string; response: Pending<ListedConversation> }[] = [];
  sends: { target: SendTarget; sendId: string; body: string; response: Pending<Message> }[] = [];
  blocks: { target: SendTarget; response: Pending<null> }[] = [];
  unblocks: { partnerId: string; response: Pending<null> }[] = [];
  blockedLists: { after: string | null; response: Pending<BlockedPartners> }[] = [];
  histories: { conversationId: string; before: number | null; response: Pending<History> }[] = [];

  currentUser(): Promise<Result<Profile>> {
    const response = pending<Profile>();
    this.currentUsers.push({ response });
    return response.promise;
  }

  login(contact: string, secret: string): Promise<Result<Profile>> {
    const response = pending<Profile>();
    this.logins.push({ contact, secret, response });
    return response.promise;
  }

  logout(): Promise<Result<null>> {
    const response = pending<null>();
    this.logouts.push({ response });
    return response.promise;
  }

  apply(contact: string, language: Language): Promise<Result<null>> {
    const response = pending<null>();
    this.applications.push({ contact, language, response });
    return response.promise;
  }

  completeRegistration(confirmation: string, input: Registration): Promise<Result<null>> {
    const response = pending<null>();
    this.registrations.push({ confirmation, input, response });
    return response.promise;
  }

  applyReset(contact: string, language: Language): Promise<Result<null>> {
    const response = pending<null>();
    this.resetApplications.push({ contact, language, response });
    return response.promise;
  }

  completeReset(reset: string, secret: string, language: Language): Promise<Result<null>> {
    const response = pending<null>();
    this.resets.push({ reset, secret, language, response });
    return response.promise;
  }

  changeSecret(current: string, next: string): Promise<Result<null>> {
    const response = pending<null>();
    this.changes.push({ current, next, response });
    return response.promise;
  }

  editProfile(patch: ProfilePatch): Promise<Result<Profile>> {
    const response = pending<Profile>();
    this.edits.push({ patch, response });
    return response.promise;
  }

  applyContactChange(current: string, contact: string, language: Language): Promise<Result<null>> {
    const response = pending<null>();
    this.contactChanges.push({ current, contact, language, response });
    return response.promise;
  }

  confirmContactChange(change: string): Promise<Result<null>> {
    const response = pending<null>();
    this.confirmations.push({ change, response });
    return response.promise;
  }

  openStream(handlers: StreamHandlers): Stream {
    const entry = fakeStream(handlers);
    this.streams.push(entry);
    return {
      opened: entry.opened.promise,
      close: () => {
        entry.closed = true;
      },
    };
  }

  findConversation(handle: string): Promise<Result<FoundConversation>> {
    const response = pending<FoundConversation>();
    this.finds.push({ handle, response });
    return response.promise;
  }

  listConversations(after: string | null): Promise<Result<ConversationList>> {
    const response = pending<ConversationList>();
    this.lists.push({ after, response });
    return response.promise;
  }

  readListedConversation(conversationId: string): Promise<Result<ListedConversation>> {
    const response = pending<ListedConversation>();
    this.listed.push({ conversationId, response });
    return response.promise;
  }

  sendMessage(target: SendTarget, sendId: string, body: string): Promise<Result<Message>> {
    const response = pending<Message>();
    this.sends.push({ target, sendId, body, response });
    return response.promise;
  }

  blockPartner(target: SendTarget): Promise<Result<null>> {
    const response = pending<null>();
    this.blocks.push({ target, response });
    return response.promise;
  }

  unblockPartner(partnerId: string): Promise<Result<null>> {
    const response = pending<null>();
    this.unblocks.push({ partnerId, response });
    return response.promise;
  }

  listBlockedPartners(after: string | null): Promise<Result<BlockedPartners>> {
    const response = pending<BlockedPartners>();
    this.blockedLists.push({ after, response });
    return response.promise;
  }

  readHistory(conversationId: string, before: number | null): Promise<Result<History>> {
    const response = pending<History>();
    this.histories.push({ conversationId, before, response });
    return response.promise;
  }
}

// FakeLanguageStore は、端末に保つ値の、偽の実装。書かれた値を覚える。keeps が false であれば、書いても、何も保たない。
export class FakeLanguageStore implements LanguageStore {
  writes: Language[] = [];

  constructor(
    private kept: string | null = null,
    private readonly options: { keeps: boolean } = { keeps: true },
  ) {}

  read(): string | null {
    return this.kept;
  }

  write(language: Language): void {
    this.writes.push(language);
    if (this.options.keeps) this.kept = language;
  }
}

export function last<T>(items: T[]): T {
  const item = items[items.length - 1];
  if (item === undefined) throw new Error('要求が、送られていない');
  return item;
}

export const alice: Profile = { id: 'id-alice', handle: 'alice', displayName: 'Alice' };
export const bob: Profile = { id: 'id-bob', handle: 'bob', displayName: 'Bob' };
export const carol: Profile = { id: 'id-carol', handle: 'carol', displayName: 'Carol' };

// Alice と、Bob、Carol との会話の識別子。
export const CONV = 'conv-alice-bob';
export const OTHER = 'conv-alice-carol';

export function message(position: number, overrides: Partial<Message> = {}): Message {
  return {
    conversationId: CONV,
    position,
    senderId: bob.id,
    sentAt: '2026-12-27T03:04:05.678Z',
    body: `本文 ${position}`,
    ...overrides,
  };
}

// delivery は、届いたメッセージの、配信の内容を作る。参加者は、断りがなければ、Alice と Bob である。
export function delivery(item: Message, participantIds: readonly [string, string] = [alice.id, bob.id]): Delivery {
  return { kind: 'message', participantIds, message: item };
}

// presenceChange は、user のプレゼンスの変化の、配信の内容を作る。revision は、順を示す値である。
export function presenceChange(user: Profile, online: boolean, revision: number): Delivery {
  return { kind: 'presence', userId: user.id, presence: { online, revision } };
}

// at は、テストの中で比べる日時を作る。n が大きいほど、新しい。
export function at(n: number): string {
  return new Date(Date.UTC(2026, 11, 27, 0, 0, 0, n)).toISOString();
}

// found は、応答が示す、相手との会話を求めた結果を作る。断りがなければ、相手をブロックしていない。
export function found(partner: Profile, conversationId: string | null, blocking = false): FoundConversation {
  return { partner, conversationId, blocking };
}

// unnamed は、識別名を示されなかった、相手のプロフィールを作る。
export function unnamed({ id, displayName }: Profile): Partner {
  return { id, handle: null, displayName };
}

// listed は、応答が示す、会話の一覧の1件を作る。会話は、相手によって決まる。相手は、断りがなければ、オフラインであり、
// ブロックしていない。
export function listed(
  partner: Profile,
  n: number,
  partnerPresence: PresenceValue = { online: false, revision: 0 },
): ListedConversation {
  return { conversationId: `conv-alice-${partner.handle}`, partner, partnerPresence, lastSentAt: at(n), blocking: false };
}

// settle は、約束の続きを、進める。時計は、進めない。
export async function settle(): Promise<void> {
  await vi.advanceTimersByTimeAsync(0);
}

// sendIds は、送信の識別子を、send-1 から順に作る関数を返す。
export function sendIds(): () => string {
  let count = 0;
  return () => {
    count += 1;
    return `send-${count}`;
  };
}
