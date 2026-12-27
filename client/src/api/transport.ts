// 通信(ADR-0002、ADR-0003)。状態と手順が定義した、Transport の実装である。
// 要求は、fetch で送り、配信は、WebSocket で受ける。経路と、JSON の項目は、サーバーのハンドラーと、同じである。

import type { History, Message, Result, SendTarget, Stream, Transport } from '../chat/types';

// 操作する利用者の名乗りを添える、ヘッダーの名前(仮実装、AUTH-02)。
// 配信の接続だけは、問い合わせの引数 user で添える。ブラウザの WebSocket は、ヘッダーを加えられないためである。
const ACTOR_HEADER = 'X-Chat-User';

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

function parseConversation(value: unknown): string | null | undefined {
  if (!isRecord(value)) return undefined;
  const { conversationId } = value;
  if (conversationId === null || typeof conversationId === 'string') return conversationId;
  return undefined;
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

// request は、要求を送り、応答を、結果に直す。
//
// - サーバーに到達できない場合は、到達できない(CMN-09)。
// - 成功の応答は、parse で読む。読めない応答は、失敗として扱う。
// - 拒否の応答は、符号を返す。符号を読めない応答と、処理の失敗(internal)は、失敗である(CMN-07)。
async function request<T>(
  url: URL,
  init: RequestInit,
  parse: (value: unknown) => T | undefined,
): Promise<Result<T>> {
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
  const code = isRecord(value) ? value.error : undefined;
  if (typeof code !== 'string' || code === 'internal') return { kind: 'failed' };
  return { kind: 'rejected', code };
}

// createTransport は、origin(アプリを開いた出所)のサーバーと通信する、Transport を作る。
export function createTransport(origin: string): Transport {
  return {
    openStream(user: string, onMessage: (message: Message) => void): Stream {
      const url = new URL('/api/stream', origin);
      url.protocol = url.protocol === 'https:' ? 'wss:' : 'ws:';
      url.searchParams.set('user', user);
      const socket = new WebSocket(url);
      const opened = new Promise<Result<void>>((resolve) => {
        socket.addEventListener('open', () => resolve({ kind: 'ok', value: undefined }));
        // 成り立つ前に、閉じた。ブラウザは、接続の拒否と、失敗を、見分けさせない。
        // 成り立った後に閉じた場合は、結果が、既に決まっており、何も起きない。
        socket.addEventListener('close', () => resolve({ kind: 'unreachable' }));
      });
      socket.addEventListener('message', (event: MessageEvent<unknown>) => {
        if (typeof event.data !== 'string') return;
        let value: unknown;
        try {
          value = JSON.parse(event.data);
        } catch {
          return;
        }
        const message = parseMessage(value);
        if (message !== undefined) onMessage(message);
      });
      return { opened, close: () => socket.close() };
    },

    findConversation(user: string, partner: string): Promise<Result<string | null>> {
      const url = new URL('/api/conversations', origin);
      url.searchParams.set('partner', partner);
      return request(url, { headers: { [ACTOR_HEADER]: user } }, parseConversation);
    },

    sendMessage(user: string, target: SendTarget, sendId: string, body: string): Promise<Result<Message>> {
      return request(
        new URL('/api/messages', origin),
        {
          method: 'POST',
          headers: { [ACTOR_HEADER]: user, 'Content-Type': 'application/json' },
          body: JSON.stringify({ ...target, sendId, body }),
        },
        parseMessage,
      );
    },

    readHistory(user: string, conversationId: string, before: number | null): Promise<Result<History>> {
      const url = new URL(`/api/conversations/${encodeURIComponent(conversationId)}/messages`, origin);
      if (before !== null) url.searchParams.set('before', String(before));
      return request(url, { headers: { [ACTOR_HEADER]: user } }, parseHistory);
    },
  };
}
