// 画面が示す文言(仮実装、CMN-06)。日本語で示す。多言語対応を扱うスライスで、置き換える。

import type { Notice } from '../chat/request';

export const texts = {
  selectUser: '利用者を選んでください',
  connecting: '接続しています',
  connectFailed: '操作を完了できませんでした。利用者を選び直してください。',
  actingAs: (name: string): string => `${name} として操作しています`,
  selectPartner: '相手を選んでください',
  noMessages: 'メッセージは、まだありません',
  loadOlder: '以前のメッセージを読み込む',
  noOlder: 'これより前のメッセージは、ありません',
  messages: 'メッセージ',
  body: '本文',
  send: '送信',
  historyLost: '履歴を取得できませんでした。会話を開き直してください。',
} as const;

const notices: Record<Notice, string> = {
  unknownUser: '利用者を確かめられませんでした。アプリを開き直して、利用者を選び直してください。',
  partnerIsSelf: '自分自身は、相手にできません',
  partnerNotFound: '相手が見つかりません',
  conversationNotFound: '会話が見つかりません',
  bodyInvalidChar: '送信できませんでした。使えない文字が含まれています',
  bodyTooLong: '送信できませんでした。本文が長すぎます(2,000文字まで)',
  bodyEmpty: '送信できませんでした。本文が空です',
  sendRejected: '送信できませんでした',
  historyRejected: '履歴を読み込めませんでした',
  incomplete: '操作を完了できませんでした。もう一度、お試しください。',
};

// noticeText は、完了しなかった操作について、示す文言を返す。
export function noticeText(notice: Notice): string {
  return notices[notice];
}
