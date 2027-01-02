// 画面の種類ごとの、状態の型(ADR-0012)。示す画面は、app.ts が、1つだけ持つ。

import type { Account } from './account';
import type { Chat } from './chat';
import type { Notice } from './request';
import type { Profile, ProfileErrors, Registration } from './types';

// LoginForm は、ログインの部分。busy は、応答を待つ間、true である(ほかの部分も、同じ)。
export interface LoginForm {
  contact: string;
  secret: string;
  busy: boolean;
  notice: Notice | null;
}

// SignInScreen は、ログインの画面。ログインを求める表示を兼ねる。
export interface SignInScreen {
  kind: 'signIn';
  // reason は、この画面に替わった理由のうち、示すもの。
  // loginRequired は、ログイン状態が無効になったこと(AUTH-26)、registered は、登録が完了したこと(AUTH-11)、
  // resetCompleted は、再設定が完了したこと(AUTH-30)、contactChangeLogin は、連絡先の変更を完了するには、ログインが要ること
  // (AUTH-23)である。
  reason: 'loginRequired' | 'registered' | 'resetCompleted' | 'contactChangeLogin' | null;
  login: LoginForm;
}

// Purpose は、申し込みの種類。registration は、登録(AUTH-08)、reset は、再設定(AUTH-28)である。
export type Purpose = 'registration' | 'reset';

// ApplicationScreen は、申し込みの画面。ログインの画面から移り、戻れる(AUTH-23)。
export interface ApplicationScreen {
  kind: 'application';
  purpose: Purpose;
  contact: string;
  busy: boolean;
  // accepted は、案内を送ったことを示す。
  accepted: boolean;
  notice: Notice | null;
}

// RegisterScreen は、登録を続ける画面(AUTH-11)。
export interface RegisterScreen {
  kind: 'register';
  input: Registration;
  busy: boolean;
  // invalid は、案内が、無効であることを示す(AUTH-15)。以後、入力を受け付けない。
  invalid: boolean;
  notice: Notice | null;
  // errors は、正しくない項目と、その理由(AUTH-16)。
  errors: ProfileErrors;
}

// ResetScreen は、再設定を続ける画面(AUTH-30)。
export interface ResetScreen {
  kind: 'reset';
  // secret は、新しい秘密。
  secret: string;
  busy: boolean;
  // invalid は、案内が、無効であることを示す(AUTH-34)。以後、入力を受け付けない。
  invalid: boolean;
  notice: Notice | null;
}

// ConfirmContactScreen は、連絡先の確認を完了する画面(AUTH-51)。
export interface ConfirmContactScreen {
  kind: 'confirmContact';
  // me は、ログインしている利用者。
  me: Profile;
  busy: boolean;
  // invalid は、案内が、無効であることを示す(AUTH-57)。以後、完了を受け付けない。
  invalid: boolean;
  notice: Notice | null;
}

// HomeScreen は、ログイン済みの画面(AUTH-23)。
export interface HomeScreen {
  kind: 'home';
  me: Profile;
  chat: Chat;
  account: Account;
  // disconnected は、配信の接続が切れていることを、示すか(RCN-01)。復帰を終えるまで、true である。
  disconnected: boolean;
  // contactChanged は、連絡先を変更したことを示す(AUTH-51)。確認を完了した後に、初めて示す画面でだけ、true である。
  contactChanged: boolean;
  // loggingOut は、ログアウトの応答を待つ間、true である。
  loggingOut: boolean;
  // notice は、ログアウトが、完了しなかった場合に、示すこと。
  notice: Notice | null;
}

// Screen は、示す画面。画面が替わると、前の画面が持っていた情報は、残らない。
// checking は、確かめている間、incomplete は、アプリを開く手順が、完了しなかった場合である。
export type Screen =
  | { kind: 'checking' }
  | { kind: 'incomplete' }
  | SignInScreen
  | ApplicationScreen
  | RegisterScreen
  | ResetScreen
  | ConfirmContactScreen
  | HomeScreen;
