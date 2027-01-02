// 画面が示す文言の型と、表示言語による選び方(LNG-05、ADR-0016)。文は、言語ごとの一覧(texts-ja.ts、texts-en.ts)に置く。
//
// どちらの一覧も、型 Texts に合わせる。一方の言語にしかない文言は、型の検査(svelte-check)が、エラーにする。
// 画面の部品は、文言を、直接書かずに、渡された一覧から読む。

import type { EditKind } from '../../state/account';
import type { Language } from '../../state/language';
import type { ShownPresence } from '../../state/presence';
import type { Notice } from '../../state/request';
import type { Purpose, SignInScreen } from '../../state/screens';
import type { FieldReason, Partner, Profile } from '../../state/types';
import { en } from './texts-en';
import { ja } from './texts-ja';

export interface ApplicationTexts {
  // lead と open は、ログインの画面が示す、申し込みの画面へ移る案内と、操作。
  lead: string;
  open: string;
  heading: string;
  submit: string;
  // accepted は、案内を送ったこと。
  accepted: string;
}

export interface Texts {
  // title は、ブラウザが示す、画面の題。
  title: string;
  // languageLabel は、表示言語を選ぶ部分の名前。
  languageLabel: string;
  // dateTime は、日時(RFC 3339 の形)の表記(LNG-06)。
  dateTime: (dateTime: string) => string;

  checking: string;
  incomplete: string;
  retry: string;
  contact: string;
  secret: string;
  loginHeading: string;
  login: string;
  // applications は、申し込みの種類ごとの文言(AUTH-08、AUTH-28)。
  applications: Record<Purpose, ApplicationTexts>;
  backToSignIn: string;
  registerHeading: string;
  newHandle: string;
  newDisplayName: string;
  newSecret: string;
  // rules は、入力の条件。入力の名前とは別に、近くに示す。
  rules: { handle: string; displayName: string; newSecret: string };
  register: string;
  resetHeading: string;
  completeReset: string;
  changeHeading: string;
  changeSecret: string;
  secretChanged: string;
  currentSecret: string;
  profileHeading: string;
  editProfile: string;
  profileChanged: string;
  contactChangeHeading: string;
  newContact: string;
  applyContactChange: string;
  contactChangeAccepted: string;
  confirmContactHeading: string;
  // confirmingContactOf は、確認を完了する画面が示す、連絡先が変わる利用者(AUTH-23)。
  confirmingContactOf: (me: Profile) => string;
  confirmContactChange: string;
  cancel: string;
  contactChanged: string;
  // replacementSecret は、再設定と変更での、新しい秘密の、入力の名前。
  replacementSecret: string;
  // disconnected は、配信の接続が切れていること(RCN-01)。
  disconnected: string;
  // accountHeading は、ログインしている利用者の部分の見出し。
  accountHeading: string;
  // openEdit は、編集を選ぶ操作。
  openEdit: Record<EditKind, string>;
  closeEdit: string;
  logout: string;
  conversationsHeading: string;
  noConversations: string;
  loadMoreConversations: string;
  noMoreConversations: string;
  conversationsIncomplete: string;
  findHeading: string;
  partnerHandle: string;
  openConversation: string;
  // conversationWith は、開いている会話の見出し。
  conversationWith: (partner: Partner) => string;
  // presence は、相手のプレゼンス(PRES-05)。
  presence: Record<NonNullable<ShownPresence>, string>;
  noMessages: string;
  loadOlder: string;
  noOlder: string;
  messages: string;
  body: string;
  send: string;
  historyLost: string;
  // block と unblock は、ブロックと、解除の操作(BLK-01、BLK-06)。
  block: string;
  unblock: string;
  // blockingPartner は、開いている会話の相手を、ブロックしていること(BLK-08)。
  blockingPartner: string;
  blockedHeading: string;
  openBlocked: string;
  closeBlocked: string;
  noBlocked: string;
  loadMoreBlocked: string;
  noMoreBlocked: string;
  blockedIncomplete: string;

  // notices は、完了しなかった操作について、示す文言。
  notices: Record<Notice, string>;
  // fieldReasons は、正しくない項目について、示す文言(AUTH-16、AUTH-47)。
  fieldReasons: Record<FieldReason, string>;
  // signInReasons は、ログインの画面に替わった理由について、示す文言。
  signInReasons: Record<NonNullable<SignInScreen['reason']>, string>;
}

const all: Record<Language, Texts> = { ja, en };

// textsFor は、表示言語の一覧を返す。言語から、文言を選ぶ記述は、ここだけに置く。
export function textsFor(language: Language): Texts {
  return all[language];
}

// reasonText は、正しくない項目の理由の文言を返す。理由がない場合は、undefined である。
export function reasonText(t: Texts, reason: FieldReason | undefined): string | undefined {
  return reason === undefined ? undefined : t.fieldReasons[reason];
}

// languageChoices は、選べる言語と、その言語での名前。名前は、表示言語に依らない(LNG-03)ため、一覧に入れない。
export const languageChoices: readonly { language: Language; name: string }[] = [
  { language: 'ja', name: '日本語' },
  { language: 'en', name: 'English' },
];
