// 状態と手順が使う型と、通信に求める操作(ADR-0002)。通信(api/)は、ここから、型だけを import する。

import type { Language } from './language';

// Profile は、利用者のプロフィール。id は、利用者を識別する値であり、画面には、示さない。
// 会話を求める要求では、相手の指定に使えない(CNV-02)。相手を指定する送信には、識別名とともに添える(MSG-05)。
export interface Profile {
  id: string;
  handle: string;
  displayName: string;
}

// Partner は、識別名を欠きうる、相手のプロフィール。handle が null は、識別名を、示されなかったことを表す(CNV-08、BLK-10)。
export type Partner = Omit<Profile, 'handle'> & { handle: string | null };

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

// PresenceValue は、システムが定めた、利用者のプレゼンス(PRES-04)。
export interface PresenceValue {
  online: boolean;
  // revision は、順を示す値。同じ利用者について、大きいほど、新しい。
  revision: number;
}

// Delivery は、配信で届く内容。メッセージか、プレゼンスの変化の、どちらかである。
export type Delivery = MessageDelivery | PresenceDelivery;

// MessageDelivery は、届いたメッセージ(MSG-13)。
export interface MessageDelivery {
  kind: 'message';
  // participantIds は、会話の参加者の2人の、利用者を識別する値。順は、定まらない。
  participantIds: readonly [string, string];
  message: Message;
}

// PresenceDelivery は、届いた、プレゼンスの変化(PRES-04)。
export interface PresenceDelivery {
  kind: 'presence';
  // userId は、プレゼンスが変わった利用者を、識別する値。
  userId: string;
  // presence は、変わった後のプレゼンス。
  presence: PresenceValue;
}

// FieldReason は、登録の完了と、プロフィールの編集の、項目ごとの、拒否の理由(AUTH-16、AUTH-47)。
export type FieldReason = 'too_short' | 'too_long' | 'invalid_char' | 'empty';

// ProfileErrors は、正しくない項目と、その理由(AUTH-16、AUTH-47)。正しい項目は、含めない。
export interface ProfileErrors {
  handle?: FieldReason;
  displayName?: FieldReason;
  secret?: FieldReason;
}

// Result は、要求の結果。成功、拒否(符号)、失敗、到達できない、のいずれかである。
export type Result<T> =
  | { kind: 'ok'; value: T }
  // fields は、符号が profile_invalid の場合にだけ、入る。
  | { kind: 'rejected'; code: string; fields?: ProfileErrors }
  | { kind: 'failed' }
  | { kind: 'unreachable' };

// FoundConversation は、相手との1on1会話を求めた結果(CNV-02)。成立していない場合、conversationId は、null である。
export interface FoundConversation {
  partner: Profile;
  conversationId: string | null;
  // blocking は、ログインしている利用者が、相手をブロックしているか(BLK-08)。
  blocking: boolean;
}

// ListedConversation は、会話の一覧の1件(CNV-08)。一覧の応答と、一覧の1件分の応答(CNV-13)で、同じ形である。
export interface ListedConversation {
  conversationId: string;
  partner: Partner;
  // partnerPresence は、応答を作る時点の、相手のプレゼンス(PRES-04)。null は、示されなかったことを表す。
  partnerPresence: PresenceValue | null;
  // lastSentAt は、最後の送信の日時。形は、Message の sentAt と、同じである。
  lastSentAt: string;
  // blocking は、FoundConversation のものと、同じである。
  blocking: boolean;
}

// ConversationList は、会話の一覧の応答(CNV-08)。next は、続きの位置を示す値であり、null は、続きが残っていないことを表す。
export interface ConversationList {
  conversations: ListedConversation[];
  next: string | null;
}

// BlockedPartners は、ブロックしている相手の一覧の応答(BLK-10)。next は、ConversationList のものと、同じである。
export interface BlockedPartners {
  partners: Partner[];
  next: string | null;
}

// History は、履歴の応答。messages は、順序の昇順である。
export interface History {
  messages: Message[];
  hasMore: boolean;
}

// SendTarget は、送信(MSG-05)と、ブロック(BLK-01)の形。会話を指定する形か、相手を、識別名(partner)と、識別する値(partnerId)の、両方で指定する形の、
// どちらかである。
export type SendTarget = { conversationId: string } | { partner: string; partnerId: string };

// Registration は、登録の完了の入力(AUTH-11)。
export interface Registration {
  handle: string;
  displayName: string;
  secret: string;
}

// ProfilePatch は、プロフィールの編集で、書き換える項目(AUTH-43)。ない項目は、変えない。
export type ProfilePatch = Partial<Pick<Profile, 'handle' | 'displayName'>>;

// Stream は、開こうとしている、または、開いている、配信の接続。
export interface Stream {
  // opened は、接続が成り立った時に、成功になる。成り立たなかった場合は、成功のほかになる。
  opened: Promise<Result<null>>;
  close(): void;
}

// StreamHandlers は、配信の接続から、状態と手順への知らせ(ADR-0018)。通信は、その接続が、捨てられたかどうかを、見分けない。
export interface StreamHandlers {
  // 接続で、何かを受け取るたびに呼ぶ(合図、配信、読み取れない内容)。配信では、onDelivery より先に呼ぶ。
  onReceived(): void;
  onDelivery(delivery: Delivery): void;
  // 接続が閉じた時に、次のどちらかを、1回呼ぶ(成り立つ前に閉じた場合を含む)。onSessionEnded は、ログイン状態の終わりを示す符号
  // (ADR-0011)で閉じた場合(AUTH-26)、onClosed は、そのほかの場合である。成り立つ前に閉じた場合は、opened が、成功でない結果に
  // なるより先に呼ぶ。
  onClosed(): void;
  onSessionEnded(): void;
}

// Transport は、状態と手順が、通信に求める操作。応答を待つ時間(CMN-08)は、状態と手順が計る。
// 示すもののない成功は、null である。
export interface Transport {
  // ログイン状態を確かめる(AUTH-23)。
  currentUser(): Promise<Result<Profile>>;
  login(contact: string, secret: string): Promise<Result<Profile>>;
  logout(): Promise<Result<null>>;
  // 登録を申し込む(AUTH-08)。language は、案内の言語になる、表示言語である(LNG-07)。
  apply(contact: string, language: Language): Promise<Result<null>>;
  // 登録を完了する(AUTH-11)。confirmation は、確認のための資格である。
  completeRegistration(confirmation: string, input: Registration): Promise<Result<null>>;
  // 再設定を申し込む(AUTH-28)。language は、apply と同じである。
  applyReset(contact: string, language: Language): Promise<Result<null>>;
  // 再設定を完了する(AUTH-30)。reset は、再設定のための資格、secret は、新しい秘密である。
  completeReset(reset: string, secret: string, language: Language): Promise<Result<null>>;
  // 認証に用いる秘密を変更する(AUTH-36)。current は、現在の秘密、next は、新しい秘密である。
  changeSecret(current: string, next: string): Promise<Result<null>>;
  // プロフィールを編集する(AUTH-43)。結果は、変更後のプロフィールである。
  editProfile(patch: ProfilePatch): Promise<Result<Profile>>;
  // 連絡先の変更を申し込む(AUTH-49)。current は、現在の秘密、contact は、新しい連絡先である。language は、apply と同じである。
  applyContactChange(current: string, contact: string, language: Language): Promise<Result<null>>;
  // 連絡先の確認を完了する(AUTH-51)。change は、変更のための資格である。
  confirmContactChange(change: string): Promise<Result<null>>;
  // 配信の接続を開く(MSG-13)。
  openStream(handlers: StreamHandlers): Stream;
  // 相手を、識別名で指定して、1on1会話を求める(CNV-02)。
  findConversation(handle: string): Promise<Result<FoundConversation>>;
  // 会話の一覧を求める(CNV-08)。after は、続きの位置を示す値であり、null は、指定がないことを表す。
  listConversations(after: string | null): Promise<Result<ConversationList>>;
  // 一覧の1件分を求める(CNV-13)。
  readListedConversation(conversationId: string): Promise<Result<ListedConversation>>;
  sendMessage(target: SendTarget, sendId: string, body: string): Promise<Result<Message>>;
  // 相手をブロックする(BLK-01)。
  blockPartner(target: SendTarget): Promise<Result<null>>;
  // ブロックを解除する(BLK-06)。partnerId は、相手を識別する値である。
  unblockPartner(partnerId: string): Promise<Result<null>>;
  // ブロックしている相手の一覧を求める(BLK-10)。after は、listConversations と同じである。
  listBlockedPartners(after: string | null): Promise<Result<BlockedPartners>>;
  // 履歴を求める(MSG-15)。before は、起点のメッセージの順序であり、null は、指定がないことを表す。
  readHistory(conversationId: string, before: number | null): Promise<Result<History>>;
}
