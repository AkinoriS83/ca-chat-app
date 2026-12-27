// 状態と手順が使う型と、通信に求める操作(ADR-0002)。通信(api/)は、ここから、型だけを import する。

// Message は、サーバーが渡すメッセージ。送信の完了、履歴、配信で、同じ形である(MSG-13)。
export interface Message {
  conversationId: string;
  // position は、会話の中の順序(MSG-07)。
  position: number;
  senderId: string;
  // sentAt は、送信の日時。協定世界時の、RFC 3339 の形である。
  sentAt: string;
  body: string;
}

// Result は、要求の結果。成功、拒否(符号)、失敗、到達できない、のいずれかである。
export type Result<T> =
  | { kind: 'ok'; value: T }
  | { kind: 'rejected'; code: string }
  | { kind: 'failed' }
  | { kind: 'unreachable' };

// History は、履歴の応答。messages は、順序の昇順である。
export interface History {
  messages: Message[];
  hasMore: boolean;
}

// SendTarget は、送信の形(MSG-05)。会話を指定する形か、相手を指定する形の、どちらかである。
export type SendTarget = { conversationId: string } | { partnerId: string };

// Stream は、開こうとしている、または、開いている、配信の接続。
export interface Stream {
  // opened は、接続が成り立った時に、成功になる。成り立たなかった場合は、成功のほかになる。
  opened: Promise<Result<void>>;
  close(): void;
}

// Transport は、状態と手順が、通信に求める操作。応答を待つ時間(CMN-08)は、状態と手順が計る。
export interface Transport {
  // 配信の接続を開く(MSG-13)。user は、操作する利用者の名乗りである(仮実装、AUTH-02)。
  openStream(user: string, onMessage: (message: Message) => void): Stream;
  // 相手との1on1会話を求める(CNV-02)。成立していない場合は、null である。
  findConversation(user: string, partner: string): Promise<Result<string | null>>;
  sendMessage(user: string, target: SendTarget, sendId: string, body: string): Promise<Result<Message>>;
  // 履歴を求める(MSG-15)。before は、起点のメッセージの順序であり、null は、指定がないことを表す。
  readHistory(user: string, conversationId: string, before: number | null): Promise<Result<History>>;
}
