// 通信(ADR-0002、ADR-0003)。状態と手順が定義した、Transport の実装である。
// 要求は、fetch で送り、配信は、WebSocket で受ける。経路と、JSON の項目は、サーバーのハンドラーと、同じである。

import type { Language } from '../state/language';
import type {
  BlockedPartners,
  ConversationList,
  Delivery,
  FieldReason,
  FoundConversation,
  History,
  ListedConversation,
  Message,
  MessageDelivery,
  Partner,
  PresenceDelivery,
  PresenceValue,
  Profile,
  ProfileErrors,
  ProfilePatch,
  Registration,
  Result,
  SendTarget,
  Stream,
  StreamHandlers,
  Transport,
} from '../state/types';

// アプリの端末が送ったことを示す、固定のヘッダー(CMN-03、ADR-0010)。値は、秘密ではなく、サーバーは、値を見ない。
// 要求を送る、1箇所(request)で添える。配信の接続は、要さない(ブラウザの WebSocket は、ヘッダーを加えられない)。
const CLIENT_HEADER = 'X-Chat-Client';

// サーバーが、ログイン状態が無効になったために、配信の接続を閉じる時の、符号(ADR-0011)。
const SESSION_ENDED = 4001;

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null;
}

// parseItems は、並びの、すべての項目を、parse で読む。1つでも、読めなければ、undefined である。
function parseItems<T>(value: unknown, parse: (item: unknown) => T | undefined): T[] | undefined {
  if (!Array.isArray(value)) return undefined;
  const parsed: T[] = [];
  for (const item of value) {
    const one = parse(item);
    if (one === undefined) return undefined;
    parsed.push(one);
  }
  return parsed;
}

function isDateTime(value: unknown): value is string {
  return typeof value === 'string' && !Number.isNaN(Date.parse(value));
}

function parseMessage(value: unknown): Message | undefined {
  if (!isRecord(value)) return undefined;
  const { conversationId, position, senderId, sentAt, body } = value;
  if (typeof conversationId !== 'string' || typeof senderId !== 'string' || typeof body !== 'string') return undefined;
  if (typeof position !== 'number' || !Number.isSafeInteger(position)) return undefined;
  if (!isDateTime(sentAt)) return undefined;
  return { conversationId, position, senderId, sentAt, body };
}

function parseProfile(value: unknown): Profile | undefined {
  if (!isRecord(value)) return undefined;
  const { id, handle, displayName } = value;
  if (typeof id !== 'string' || typeof handle !== 'string' || typeof displayName !== 'string') return undefined;
  return { id, handle, displayName };
}

// parsePartner は、識別名を欠きうる、相手のプロフィールを読む。識別名は、null の場合に限り、示されなかったものとして扱う。
function parsePartner(value: unknown): Partner | undefined {
  if (!isRecord(value)) return undefined;
  const { id, handle, displayName } = value;
  if (typeof id !== 'string' || typeof displayName !== 'string') return undefined;
  if (handle !== null && typeof handle !== 'string') return undefined;
  return { id, handle, displayName };
}

function parseConversation(value: unknown): FoundConversation | undefined {
  if (!isRecord(value)) return undefined;
  const partner = parseProfile(value.partner);
  const { conversationId, blocking } = value;
  if (partner === undefined || (conversationId !== null && typeof conversationId !== 'string')) return undefined;
  if (typeof blocking !== 'boolean') return undefined;
  return { partner, conversationId, blocking };
}

function parsePresence(value: unknown): PresenceValue | undefined {
  if (!isRecord(value)) return undefined;
  const { online, revision } = value;
  if (typeof online !== 'boolean') return undefined;
  if (typeof revision !== 'number' || !Number.isSafeInteger(revision)) return undefined;
  return { online, revision };
}

function parseListedConversation(value: unknown): ListedConversation | undefined {
  if (!isRecord(value)) return undefined;
  const partner = parsePartner(value.partner);
  const partnerPresence = value.partnerPresence === null ? null : parsePresence(value.partnerPresence);
  const { conversationId, lastSentAt, blocking } = value;
  if (partner === undefined || partnerPresence === undefined) return undefined;
  if (typeof conversationId !== 'string' || !isDateTime(lastSentAt)) return undefined;
  if (typeof blocking !== 'boolean') return undefined;
  return { conversationId, partner, partnerPresence, lastSentAt, blocking };
}

function parseConversationList(value: unknown): ConversationList | undefined {
  if (!isRecord(value)) return undefined;
  const { next } = value;
  const conversations = parseItems(value.conversations, parseListedConversation);
  if (conversations === undefined || (next !== null && typeof next !== 'string')) return undefined;
  return { conversations, next };
}

function parseBlockedPartners(value: unknown): BlockedPartners | undefined {
  if (!isRecord(value)) return undefined;
  const { next } = value;
  const partners = parseItems(value.partners, parsePartner);
  if (partners === undefined || (next !== null && typeof next !== 'string')) return undefined;
  return { partners, next };
}

function parseMessageDelivery(value: unknown): MessageDelivery | undefined {
  if (!isRecord(value) || !Array.isArray(value.participantIds)) return undefined;
  const [first, second, ...rest]: unknown[] = value.participantIds;
  const message = parseMessage(value.message);
  if (typeof first !== 'string' || typeof second !== 'string' || rest.length > 0) return undefined;
  if (message === undefined) return undefined;
  return { kind: 'message', participantIds: [first, second], message };
}

function parsePresenceDelivery(value: unknown): PresenceDelivery | undefined {
  if (!isRecord(value) || !isRecord(value.presence)) return undefined;
  const { userId } = value.presence;
  const presence = parsePresence(value.presence);
  if (typeof userId !== 'string' || presence === undefined) return undefined;
  return { kind: 'presence', userId, presence };
}

// parseDelivery は、配信で届く内容を読む。種類を示す項目はなく、どの形に読めるかで、見分ける。
function parseDelivery(value: unknown): Delivery | undefined {
  return parseMessageDelivery(value) ?? parsePresenceDelivery(value);
}

// parseEmpty は、示すもののない、成功の応答を読む。
function parseEmpty(value: unknown): null | undefined {
  return isRecord(value) ? null : undefined;
}

const fieldReasons: readonly FieldReason[] = ['too_short', 'too_long', 'invalid_char', 'empty'];

// parseProfileErrors は、項目ごとの理由(AUTH-16、AUTH-47)を読む。定めのない理由は、捨てる。
function parseProfileErrors(value: unknown): ProfileErrors {
  const errors: ProfileErrors = {};
  if (!isRecord(value)) return errors;
  for (const field of ['handle', 'displayName', 'secret'] as const) {
    const reason = fieldReasons.find((candidate) => candidate === value[field]);
    if (reason !== undefined) errors[field] = reason;
  }
  return errors;
}

function parseHistory(value: unknown): History | undefined {
  if (!isRecord(value)) return undefined;
  const { hasMore } = value;
  const messages = parseItems(value.messages, parseMessage);
  if (messages === undefined || typeof hasMore !== 'boolean') return undefined;
  return { messages, hasMore };
}

// request は、要求を送り、応答を、結果に直す。body は、JSON にして送る本体である。
// ログイン状態を示す資格は、ブラウザが、Cookie で添える。端末のプログラムは、扱わない(ADR-0010)。
//
// - サーバーに到達できない場合は、到達できない(CMN-09)。
// - 成功の応答は、parse で読む。読めない応答は、失敗として扱う。
// - 拒否の応答は、符号を返す。符号を読めない応答と、処理の失敗(internal)は、失敗である(CMN-07)。
async function request<T>(
  method: 'GET' | 'POST' | 'PUT' | 'PATCH' | 'DELETE',
  url: URL,
  parse: (value: unknown) => T | undefined,
  body?: unknown,
): Promise<Result<T>> {
  const init: RequestInit = { method, headers: { [CLIENT_HEADER]: '1' } };
  if (body !== undefined) {
    init.headers = { ...init.headers, 'Content-Type': 'application/json' };
    init.body = JSON.stringify(body);
  }
  let response: Response;
  try {
    response = await fetch(url, init);
  } catch {
    return { kind: 'unreachable' };
  }
  let value: unknown;
  try {
    value = await response.json();
  } catch {
    return { kind: 'failed' };
  }
  if (response.ok) {
    const parsed = parse(value);
    return parsed === undefined ? { kind: 'failed' } : { kind: 'ok', value: parsed };
  }
  const { error: code, fields } = isRecord(value) ? value : {};
  if (typeof code !== 'string' || code === 'internal') return { kind: 'failed' };
  if (code === 'profile_invalid') return { kind: 'rejected', code, fields: parseProfileErrors(fields) };
  return { kind: 'rejected', code };
}

// createTransport は、origin(アプリを開いた出所)のサーバーと通信する、Transport を作る。
export function createTransport(origin: string): Transport {
  const session = new URL('/api/session', origin);

  return {
    currentUser: () => request('GET', session, parseProfile),
    login: (contact: string, secret: string) => request('POST', session, parseProfile, { contact, secret }),
    logout: () => request('DELETE', session, parseEmpty),
    apply: (contact: string, language: Language) =>
      request('POST', new URL('/api/registrations', origin), parseEmpty, { contact, language }),
    completeRegistration: (confirmation: string, input: Registration) =>
      request('POST', new URL('/api/users', origin), parseEmpty, { confirmation, ...input }),
    applyReset: (contact: string, language: Language) =>
      request('POST', new URL('/api/secret-resets', origin), parseEmpty, { contact, language }),
    completeReset: (reset: string, secret: string, language: Language) =>
      request('POST', new URL('/api/secret-resets/completion', origin), parseEmpty, { reset, secret, language }),
    changeSecret: (current: string, next: string) =>
      request('PUT', new URL('/api/secret', origin), parseEmpty, { current, new: next }),
    editProfile: (patch: ProfilePatch) => request('PATCH', new URL('/api/profile', origin), parseProfile, patch),
    applyContactChange: (current: string, contact: string, language: Language) =>
      request('POST', new URL('/api/contact-changes', origin), parseEmpty, { current, contact, language }),
    confirmContactChange: (change: string) =>
      request('POST', new URL('/api/contact-changes/completion', origin), parseEmpty, { change }),

    openStream(handlers: StreamHandlers): Stream {
      const url = new URL('/api/stream', origin);
      url.protocol = url.protocol === 'https:' ? 'wss:' : 'ws:';
      const socket = new WebSocket(url);
      const opened = new Promise<Result<null>>((resolve) => {
        socket.addEventListener('open', () => resolve({ kind: 'ok', value: null }));
        socket.addEventListener('close', (event: CloseEvent) => {
          if (event.code === SESSION_ENDED) handlers.onSessionEnded();
          else handlers.onClosed();
          // 成り立つ前に、閉じた。ブラウザは、接続の拒否と、失敗を、見分けさせない。
          // 成り立った後に閉じた場合は、結果が、既に決まっており、何も起きない。
          resolve({ kind: 'unreachable' });
        });
      });
      socket.addEventListener('message', (event: MessageEvent<unknown>) => {
        // 合図を、名指ししない。読み取れない内容も、受け取ったこととして知らせ、配信として読み取れたものだけを、届ける(ADR-0018)。
        handlers.onReceived();
        if (typeof event.data !== 'string') return;
        let value: unknown;
        try {
          value = JSON.parse(event.data);
        } catch {
          return;
        }
        const delivery = parseDelivery(value);
        if (delivery !== undefined) handlers.onDelivery(delivery);
      });
      return { opened, close: () => socket.close() };
    },

    findConversation(handle: string): Promise<Result<FoundConversation>> {
      const url = new URL('/api/conversations', origin);
      url.searchParams.set('partner', handle);
      return request('GET', url, parseConversation);
    },

    listConversations(after: string | null): Promise<Result<ConversationList>> {
      const url = new URL('/api/conversation-list', origin);
      if (after !== null) url.searchParams.set('after', after);
      return request('GET', url, parseConversationList);
    },

    readListedConversation(conversationId: string): Promise<Result<ListedConversation>> {
      const url = new URL(`/api/conversation-list/${encodeURIComponent(conversationId)}`, origin);
      return request('GET', url, parseListedConversation);
    },

    sendMessage(target: SendTarget, sendId: string, body: string): Promise<Result<Message>> {
      return request('POST', new URL('/api/messages', origin), parseMessage, { ...target, sendId, body });
    },

    blockPartner: (target: SendTarget) => request('POST', new URL('/api/blocks', origin), parseEmpty, target),

    unblockPartner(partnerId: string): Promise<Result<null>> {
      const url = new URL('/api/blocks', origin);
      url.searchParams.set('partnerId', partnerId);
      return request('DELETE', url, parseEmpty);
    },

    listBlockedPartners(after: string | null): Promise<Result<BlockedPartners>> {
      const url = new URL('/api/blocks', origin);
      if (after !== null) url.searchParams.set('after', after);
      return request('GET', url, parseBlockedPartners);
    },

    readHistory(conversationId: string, before: number | null): Promise<Result<History>> {
      const url = new URL(`/api/conversations/${encodeURIComponent(conversationId)}/messages`, origin);
      if (before !== null) url.searchParams.set('before', String(before));
      return request('GET', url, parseHistory);
    },
  };
}
