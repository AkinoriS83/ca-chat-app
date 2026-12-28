// 画面が示す文言(仮実装、CMN-06)。日本語で示す。多言語対応を扱うスライスで、置き換える。

import type { SignInScreen } from '../chat/app';
import type { Notice } from '../chat/request';
import type { FieldReason, Profile } from '../chat/types';

// identity は、利用者を示す表記。表示名と、識別名からなる。
function identity({ displayName, handle }: Profile): string {
  return `${displayName}(@${handle})`;
}

export const texts = {
  checking: '読み込んでいます',
  incomplete: '操作を完了できませんでした。',
  retry: 'やり直す',
  contact: 'メールアドレス',
  secret: 'パスワード',
  loginHeading: 'ログイン',
  login: 'ログイン',
  applicationHeading: '登録の申し込み',
  apply: '登録を申し込む',
  accepted: '案内を送りました。届いたメールの行き先を開いて、登録を続けてください。',
  registerHeading: '登録を続ける',
  newHandle: '識別名(英小文字、数字、「_」。3〜20文字)',
  newDisplayName: '表示名(50文字まで)',
  newSecret: 'パスワード(15〜128文字)',
  register: '登録する',
  loggedInAs: (me: Profile): string => `${identity(me)}としてログインしています`,
  logout: 'ログアウト',
  partnerHandle: '相手の識別名',
  find: '探す',
  identity,
  openConversation: '会話を開く',
  noMessages: 'メッセージは、まだありません',
  loadOlder: '以前のメッセージを読み込む',
  noOlder: 'これより前のメッセージは、ありません',
  messages: 'メッセージ',
  body: '本文',
  send: '送信',
  historyLost: '履歴を取得できませんでした。会話を開き直してください。',
} as const;

const notices: Record<Notice, string> = {
  contactInvalid: 'メールアドレスの形式が、正しくありません',
  loginRejected: 'ログインできませんでした',
  loginFailed: 'メールアドレスか、パスワードが、正しくありません',
  tryLater: 'しばらく待ってから、やり直してください',
  confirmationInvalid: 'この案内は、無効です。登録を、申し込み直してください。',
  handleTaken: 'この識別名は、使われています。別の識別名を入力してください。',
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

const fieldReasons: Record<FieldReason, string> = {
  too_short: '短すぎます',
  too_long: '長すぎます',
  invalid_char: '使えない文字が含まれています',
  empty: '入力してください',
};

// fieldReasonText は、正しくない項目について、示す文言を返す(AUTH-16)。
export function fieldReasonText(reason: FieldReason): string {
  return fieldReasons[reason];
}

const signInReasons: Record<NonNullable<SignInScreen['reason']>, string> = {
  loginRequired: 'ログインが必要です。ログインし直してください。',
  registered: '登録が完了しました。ログインしてください。',
};

// signInReasonText は、ログインと、登録の申し込みの画面に替わった理由について、示す文言を返す。
export function signInReasonText(reason: NonNullable<SignInScreen['reason']>): string {
  return signInReasons[reason];
}
