// 通信(ADR-0002、ADR-0003)。状態と手順が定義した、Transport の実装である。
// 要求は、fetch で送り、配信は、WebSocket で受ける。経路と、JSON の項目は、サーバーのハンドラーと、同じである。

import type { Language } from '../chat/language';
import type {
  Delivery,
  FieldReason,
  FoundConversation,
  History,
  Message,
  Profile,
  ProfileErrors,
  ProfilePatch,
  Registration,
  Result,
  SendTarget,
  Stream,
  Transport,
} from '../chat/types';

// アプリの端末が送ったことを示す、固定のヘッダー(CMN-03、ADR-0010)。値は、秘密ではなく、サーバーは、値を見ない。
// 要求を送る、1箇所(request)で添える。配信の接続は、要さない(ブラウザの WebSocket は、ヘッダーを加えられない)。
const CLIENT_HEADER = 'X-Chat-Client';

// サーバーが、ログイン状態が無効になったために、配信の接続を閉じる時の、符号(ADR-0011)。
const SESSION_ENDED = 4001;

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null;
}

function parseMessage(value: unknown): Message | undefined {
  if (!isRecord(value)) return undefined;
  const { conversationId, position, senderId, sentAt, body } = value;
  if (typeof conversationId !== 'string' || typeof senderId !== 'string' || typeof body !== 'string') return undefined;
  if (typeof position !== 'number' || !Number.isSafeInteger(position)) return undefined;
  if (typeof sentAt !== 'string' || Number.isNaN(Date.parse(sentAt))) return undefined;
  return { conversationId, position, senderId, sentAt, body };
}

function parseProfile(value: unknown): Profile | undefined {
  if (!isRecord(value)) return undefined;
  const { id, handle, displayName } = value;
  if (typeof id !== 'string' || typeof handle !== 'string' || typeof displayName !== 'string') return undefined;
  return { id, handle, displayName };
}

function parseConversation(value: unknown): FoundConversation | undefined {
  if (!isRecord(value)) return undefined;
  const partner = parseProfile(value.partner);
  const { conversationId } = value;
  if (partner === undefined || (conversationId !== null && typeof conversationId !== 'string')) return undefined;
  return { partner, conversationId };
}

function parseDelivery(value: unknown): Delivery | undefined {
  if (!isRecord(value) || !Array.isArray(value.participantIds)) return undefined;
  const [first, second, ...rest]: unknown[] = value.participantIds;
  const message = parseMessage(value.message);
  if (typeof first !== 'string' || typeof second !== 'string' || rest.length > 0) return undefined;
  if (message === undefined) return undefined;
  return { participantIds: [first, second], message };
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
  const { messages, hasMore } = value;
  if (!Array.isArray(messages) || typeof hasMore !== 'boolean') return undefined;
  const parsed: Message[] = [];
  for (const item of messages) {
    const message = parseMessage(item);
    if (message === undefined) return undefined;
    parsed.push(message);
  }
  return { messages: parsed, hasMore };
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

    openStream(onDelivery: (delivery: Delivery) => void, onSessionEnded: () => void): Stream {
      const url = new URL('/api/stream', origin);
      url.protocol = url.protocol === 'https:' ? 'wss:' : 'ws:';
      const socket = new WebSocket(url);
      const opened = new Promise<Result<null>>((resolve) => {
        socket.addEventListener('open', () => resolve({ kind: 'ok', value: null }));
        // 成り立つ前に、閉じた。ブラウザは、接続の拒否と、失敗を、見分けさせない。
        // 成り立った後に閉じた場合は、結果が、既に決まっており、何も起きない。
        socket.addEventListener('close', () => resolve({ kind: 'unreachable' }));
      });
      socket.addEventListener('close', (event: CloseEvent) => {
        if (event.code === SESSION_ENDED) onSessionEnded();
      });
      socket.addEventListener('message', (event: MessageEvent<unknown>) => {
        if (typeof event.data !== 'string') return;
        let value: unknown;
        try {
          value = JSON.parse(event.data);
        } catch {
          return;
        }
        const delivery = parseDelivery(value);
        if (delivery !== undefined) onDelivery(delivery);
      });
      return { opened, close: () => socket.close() };
    },

    findConversation(handle: string): Promise<Result<FoundConversation>> {
      const url = new URL('/api/conversations', origin);
      url.searchParams.set('partner', handle);
      return request('GET', url, parseConversation);
    },

    sendMessage(target: SendTarget, sendId: string, body: string): Promise<Result<Message>> {
      return request('POST', new URL('/api/messages', origin), parseMessage, { ...target, sendId, body });
    },

    readHistory(conversationId: string, before: number | null): Promise<Result<History>> {
      const url = new URL(`/api/conversations/${encodeURIComponent(conversationId)}/messages`, origin);
      if (before !== null) url.searchParams.set('before', String(before));
      return request('GET', url, parseHistory);
    },
  };
}
