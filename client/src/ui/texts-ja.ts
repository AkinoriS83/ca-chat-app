// 日本語の文言(LNG-05)。英語の一覧(texts-en.ts)と、同じことを示す。

import type { Profile } from '../chat/types';
import { formatJa } from './datetime';
import type { Texts } from './texts';

function identity({ displayName, handle }: Profile): string {
  return `${displayName}(@${handle})`;
}

export const ja: Texts = {
  title: 'チャット',
  languageLabel: '表示言語',
  dateTime: formatJa,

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
  resetApplicationHeading: 'パスワードの再設定',
  applyReset: '再設定を申し込む',
  resetAccepted: '案内を送りました。届いたメールの行き先を開いて、再設定を続けてください。',
  resetHeading: '再設定を続ける',
  completeReset: '再設定する',
  changeHeading: 'パスワードの変更',
  changeSecret: '変更する',
  secretChanged: 'パスワードを変更しました。',
  currentSecret: '現在のパスワード',
  replacementSecret: '新しいパスワード(15〜128文字)',
  identity,
  loggedInAs: (me) => `${identity(me)}としてログインしています`,
  logout: 'ログアウト',
  partnerHandle: '相手の識別名',
  find: '探す',
  openConversation: '会話を開く',
  noMessages: 'メッセージは、まだありません',
  loadOlder: '以前のメッセージを読み込む',
  noOlder: 'これより前のメッセージは、ありません',
  messages: 'メッセージ',
  body: '本文',
  send: '送信',
  historyLost: '履歴を取得できませんでした。会話を開き直してください。',

  notices: {
    contactInvalid: 'メールアドレスの形式が、正しくありません',
    loginRejected: 'ログインできませんでした',
    loginFailed: 'メールアドレスか、パスワードが、正しくありません',
    tryLater: 'しばらく待ってから、やり直してください',
    confirmationInvalid: 'この案内は、無効です。登録を、申し込み直してください。',
    handleTaken: 'この識別名は、使われています。別の識別名を入力してください。',
    resetInvalid: 'この案内は、無効です。再設定を、申し込み直してください。',
    secretTooShort: '新しいパスワードが、短すぎます(15文字以上)',
    secretTooLong: '新しいパスワードが、長すぎます(128文字まで)',
    secretUnchanged: '新しいパスワードに、現在のパスワードと同じ値は、使えません',
    currentSecretWrong: '現在のパスワードが、正しくありません',
    changeRejected: 'パスワードを変更できませんでした',
    partnerIsSelf: '自分自身は、相手にできません',
    partnerNotFound: '相手が見つかりません',
    conversationNotFound: '会話が見つかりません',
    bodyInvalidChar: '送信できませんでした。使えない文字が含まれています',
    bodyTooLong: '送信できませんでした。本文が長すぎます(2,000文字まで)',
    bodyEmpty: '送信できませんでした。本文が空です',
    sendRejected: '送信できませんでした',
    historyRejected: '履歴を読み込めませんでした',
    incomplete: '操作を完了できませんでした。もう一度、お試しください。',
  },
  fieldReasons: {
    too_short: '短すぎます',
    too_long: '長すぎます',
    invalid_char: '使えない文字が含まれています',
    empty: '入力してください',
  },
  signInReasons: {
    loginRequired: 'ログインが必要です。ログインし直してください。',
    registered: '登録が完了しました。ログインしてください。',
    resetCompleted: 'パスワードを再設定しました。新しいパスワードで、ログインしてください。',
  },
};
