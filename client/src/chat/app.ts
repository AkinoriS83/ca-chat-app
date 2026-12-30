// 画面とログイン状態を扱う、状態と手順(ADR-0002、ADR-0012)。Svelte と、ブラウザの通信の機能に依らない。
//
// 示す画面の種類を、状態として持ち、アプリを開く手順(AUTH-23)、登録(AUTH-08、AUTH-11)、ログイン(AUTH-19)、
// 秘密の再設定(AUTH-28、AUTH-30)と変更(AUTH-36)、ログアウト(AUTH-25)、ログイン状態が無効になった時の扱い(AUTH-26)を担う。
// 会話は、chat.ts が扱う。

import { createChat, type Chat } from './chat';
import type { Language } from './language';
import { isLoginRequired, noticeFor, withTimeout, type Notice } from './request';
import type { Profile, ProfileErrors, Registration, Result, Stream, Transport } from './types';

// LoginForm は、ログインの部分。busy は、応答を待つ間、true である(ほかの部分も、同じ)。
export interface LoginForm {
  contact: string;
  secret: string;
  busy: boolean;
  notice: Notice | null;
}

// ApplicationForm は、申し込みの部分(登録、再設定)。accepted は、案内を送ったことを示す(AUTH-08、AUTH-28)。
export interface ApplicationForm {
  contact: string;
  busy: boolean;
  accepted: boolean;
  notice: Notice | null;
}

// SignInScreen は、ログインと、登録の申し込みの画面。再設定の申し込みの部分(AUTH-28)を含む。ログインを求める表示を兼ねる。
export interface SignInScreen {
  kind: 'signIn';
  // reason は、この画面に替わった理由のうち、示すもの。
  // loginRequired は、ログイン状態が無効になったこと(AUTH-26)、registered は、登録が完了したこと(AUTH-11)、
  // resetCompleted は、再設定が完了したこと(AUTH-30)である。
  reason: 'loginRequired' | 'registered' | 'resetCompleted' | null;
  login: LoginForm;
  application: ApplicationForm;
  resetApplication: ApplicationForm;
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

// SecretChangeForm は、秘密の変更の部分(AUTH-36)。changed は、変更したことを示す。次の入力まで、true である。
export interface SecretChangeForm {
  current: string;
  next: string;
  busy: boolean;
  changed: boolean;
  notice: Notice | null;
}

// HomeScreen は、ログイン済みの画面(AUTH-23)。
export interface HomeScreen {
  kind: 'home';
  me: Profile;
  chat: Chat;
  // loggingOut は、ログアウトの応答を待つ間、true である。
  loggingOut: boolean;
  // notice は、ログアウトが、完了しなかった場合に、示すこと。
  notice: Notice | null;
  secretChange: SecretChangeForm;
}

// Screen は、示す画面。画面が替わると、前の画面が持っていた情報は、残らない。
// checking は、確かめている間、incomplete は、アプリを開く手順が、完了しなかった場合である。
export type Screen =
  | { kind: 'checking' }
  | { kind: 'incomplete' }
  | SignInScreen
  | RegisterScreen
  | ResetScreen
  | HomeScreen;

export interface App {
  getScreen(): Screen;
  // 画面が変わるたびに、listener を呼ぶ。戻り値は、やめるための関数である。
  subscribe(listener: (screen: Screen) => void): () => void;
  // アプリを開く手順を、行う(やり直す)。ログイン状態を確かめて、画面を選ぶ(AUTH-23)。
  open(): void;
  // 確認の案内の行き先を開いた。ログイン状態に依らず、登録を続ける画面を示す(AUTH-23)。
  openConfirmation(confirmation: string): void;
  // 再設定の案内の行き先を開いた。ログイン状態に依らず、再設定を続ける画面を示す(AUTH-23)。
  openReset(reset: string): void;
  setLogin(patch: Partial<Pick<LoginForm, 'contact' | 'secret'>>): void;
  login(): void;
  setApplicationContact(text: string): void;
  apply(): void;
  setRegistration(patch: Partial<Registration>): void;
  completeRegistration(): void;
  setResetContact(text: string): void;
  applyReset(): void;
  setResetSecret(text: string): void;
  completeReset(): void;
  setSecretChange(patch: Partial<Pick<SecretChangeForm, 'current' | 'next'>>): void;
  changeSecret(): void;
  logout(): void;
}

export interface AppDeps {
  transport: Transport;
  // newSendId は、送信の識別子を作る(MSG-08)。
  newSendId: () => string;
  // language は、その時点の表示言語を返す(LNG-07)。
  language: () => Language;
}

// NoticeLink は、案内の行き先が運ぶ、資格の種類と値。confirm は、確認のための資格、reset は、再設定のための資格である。
export interface NoticeLink {
  kind: 'confirm' | 'reset';
  credential: string;
}

// linkFrom は、アドレスの断片から、資格の種類と値を取り出す(ADR-0012)。ない場合は、null である。
// 種類は、断片の先頭で見分ける。形式は、確かめない。正は、サーバーである。
export function linkFrom(fragment: string): NoticeLink | null {
  for (const kind of ['confirm', 'reset'] as const) {
    const prefix = `#${kind}=`;
    if (fragment.startsWith(prefix) && fragment.length > prefix.length) {
      return { kind, credential: fragment.slice(prefix.length) };
    }
  }
  return null;
}

export function createApp({ transport, newSendId, language }: AppDeps): App {
  let screen: Screen = { kind: 'checking' };
  const listeners = new Set<(screen: Screen) => void>();

  // --- 画面に示さない値。

  // generation は、画面の世代。画面を離れるたびに進め、前の画面で送った要求の結果を、捨てる。
  let generation = 0;
  // stream は、開こうとしている、または、開いている、配信の接続。
  let stream: Stream | null = null;
  // credential は、案内の行き先が運んだ資格(登録を続ける画面では、確認のためのもの、再設定を続ける画面では、
  // 再設定のためのもの)。保存領域に置かず、記録に出さない(ADR-0012)。
  let credential: string | null = null;
  // sessionEnded は、ログアウトの応答を待つ間に、ログイン状態が無効になったと、分かったことを示す。
  let sessionEnded = false;

  function show(next: Screen): void {
    screen = next;
    for (const listener of listeners) listener(screen);
  }

  // leave は、今の画面を離れる。配信の接続を閉じ、前の画面の情報を捨てて、新しい世代を返す。
  function leave(): number {
    generation += 1;
    stream?.close();
    stream = null;
    credential = null;
    sessionEnded = false;
    if (screen.kind === 'home') screen.chat.close();
    return generation;
  }

  function showSignIn(reason: SignInScreen['reason']): void {
    leave();
    show({
      kind: 'signIn',
      reason,
      login: { contact: '', secret: '', busy: false, notice: null },
      application: { contact: '', busy: false, accepted: false, notice: null },
      resetApplication: { contact: '', busy: false, accepted: false, notice: null },
    });
  }

  function open(): void {
    const gen = leave();
    show({ kind: 'checking' });
    void withTimeout(transport.currentUser()).then((outcome) => {
      if (gen !== generation) return;
      if (outcome.kind === 'ok') connect(outcome.value);
      else if (isLoginRequired(outcome)) showSignIn(null);
      else show({ kind: 'incomplete' });
    });
  }

  // connect は、配信の接続を開き、成り立った時点で、ログイン済みの画面を示す(MSG-19)。
  function connect(me: Profile): void {
    const gen = leave();
    show({ kind: 'checking' });
    const chat = createChat({
      transport,
      newSendId,
      me,
      onLoginRequired: () => {
        if (gen === generation) endSession();
      },
    });
    const opening = transport.openStream(
      (delivery) => {
        if (gen === generation) chat.receive(delivery);
      },
      () => {
        if (gen === generation) endSession();
      },
    );
    stream = opening;
    void withTimeout(opening.opened).then((outcome) => {
      if (gen !== generation) return;
      if (outcome.kind !== 'ok') {
        // 成り立たなかった接続は、閉じる。表示の後に成り立った接続を、残さないためである。
        leave();
        show({ kind: 'incomplete' });
        return;
      }
      show({
        kind: 'home',
        me,
        chat,
        loggingOut: false,
        notice: null,
        secretChange: { current: '', next: '', busy: false, changed: false, notice: null },
      });
    });
  }

  // endSession は、ログイン状態が無効になった時に、ログインを求める表示に替える(AUTH-26)。
  function endSession(): void {
    if (screen.kind !== 'home') return;
    // ログアウトの要求を送った後は、その結果を待つ。ログアウトした画面に、ログインが必要であることを示さないためである。
    if (screen.loggingOut) sessionEnded = true;
    else showSignIn('loginRequired');
  }

  function openConfirmation(value: string): void {
    leave();
    credential = value;
    show({
      kind: 'register',
      input: { handle: '', displayName: '', secret: '' },
      busy: false,
      invalid: false,
      notice: null,
      errors: {},
    });
  }

  function openReset(value: string): void {
    leave();
    credential = value;
    show({ kind: 'reset', secret: '', busy: false, invalid: false, notice: null });
  }

  function updateLogin(patch: Partial<LoginForm>): void {
    if (screen.kind === 'signIn') show({ ...screen, login: { ...screen.login, ...patch } });
  }

  function setLogin(patch: Partial<Pick<LoginForm, 'contact' | 'secret'>>): void {
    if (screen.kind === 'signIn' && !screen.login.busy) updateLogin(patch);
  }

  function login(): void {
    if (screen.kind !== 'signIn' || screen.login.busy) return;
    const gen = generation;
    const { contact, secret } = screen.login;
    updateLogin({ busy: true, notice: null });
    void withTimeout(transport.login(contact, secret)).then((outcome) => {
      if (gen !== generation) return;
      if (outcome.kind === 'ok') connect(outcome.value);
      else updateLogin({ secret: '', busy: false, notice: noticeFor('login', outcome) });
    });
  }

  // 申し込みの部分は、登録(application)と、再設定(resetApplication)の2つであり、手順は、同じである。
  type ApplicationName = 'application' | 'resetApplication';

  function updateApplication(name: ApplicationName, patch: Partial<ApplicationForm>): void {
    if (screen.kind === 'signIn') show({ ...screen, [name]: { ...screen[name], ...patch } });
  }

  function setContact(name: ApplicationName, text: string): void {
    if (screen.kind === 'signIn' && !screen[name].busy) updateApplication(name, { contact: text });
  }

  // submitApplication は、連絡先に、その時点の表示言語を添えて、申し込む(LNG-07)。
  function submitApplication(
    name: ApplicationName,
    operation: 'apply' | 'applyReset',
    send: (contact: string, language: Language) => Promise<Result<null>>,
  ): void {
    if (screen.kind !== 'signIn' || screen[name].busy) return;
    const gen = generation;
    const { contact } = screen[name];
    updateApplication(name, { busy: true, accepted: false, notice: null });
    void withTimeout(send(contact, language())).then((outcome) => {
      if (gen !== generation) return;
      if (outcome.kind === 'ok') updateApplication(name, { busy: false, accepted: true });
      else updateApplication(name, { busy: false, notice: noticeFor(operation, outcome) });
    });
  }

  function setRegistration(patch: Partial<Registration>): void {
    if (screen.kind !== 'register' || screen.busy || screen.invalid) return;
    show({ ...screen, input: { ...screen.input, ...patch } });
  }

  function completeRegistration(): void {
    if (screen.kind !== 'register' || screen.busy || screen.invalid || credential === null) return;
    const gen = generation;
    show({ ...screen, busy: true, notice: null, errors: {} });
    void withTimeout(transport.completeRegistration(credential, screen.input)).then((outcome) => {
      if (gen !== generation || screen.kind !== 'register') return;
      if (outcome.kind === 'ok') {
        showSignIn('registered');
        return;
      }
      // 識別名と表示名を保ち、秘密の入力を、空にする。
      const next: RegisterScreen = { ...screen, busy: false, input: { ...screen.input, secret: '' } };
      const errors = outcome.kind === 'rejected' ? (outcome.fields ?? {}) : {};
      if (Object.keys(errors).length > 0) {
        show({ ...next, errors });
        return;
      }
      const notice = noticeFor('register', outcome);
      show({ ...next, notice, invalid: notice === 'confirmationInvalid' });
    });
  }

  function setResetSecret(text: string): void {
    if (screen.kind !== 'reset' || screen.busy || screen.invalid) return;
    show({ ...screen, secret: text });
  }

  function completeReset(): void {
    if (screen.kind !== 'reset' || screen.busy || screen.invalid || credential === null) return;
    const gen = generation;
    show({ ...screen, busy: true, notice: null });
    void withTimeout(transport.completeReset(credential, screen.secret, language())).then((outcome) => {
      if (gen !== generation || screen.kind !== 'reset') return;
      if (outcome.kind === 'ok') {
        showSignIn('resetCompleted');
        return;
      }
      const notice = noticeFor('completeReset', outcome);
      show({ ...screen, secret: '', busy: false, notice, invalid: notice === 'resetInvalid' });
    });
  }

  function updateSecretChange(patch: Partial<SecretChangeForm>): void {
    if (screen.kind === 'home') show({ ...screen, secretChange: { ...screen.secretChange, ...patch } });
  }

  function setSecretChange(patch: Partial<Pick<SecretChangeForm, 'current' | 'next'>>): void {
    if (screen.kind === 'home' && !screen.secretChange.busy) updateSecretChange({ ...patch, changed: false });
  }

  function changeSecret(): void {
    if (screen.kind !== 'home' || screen.secretChange.busy) return;
    const gen = generation;
    const { current, next } = screen.secretChange;
    updateSecretChange({ busy: true, changed: false, notice: null });
    void withTimeout(transport.changeSecret(current, next)).then((outcome) => {
      if (gen !== generation) return;
      if (isLoginRequired(outcome)) {
        endSession();
        return;
      }
      // 完了したかどうかに依らず、2つの入力を、空にする。
      const done = { current: '', next: '', busy: false };
      if (outcome.kind === 'ok') updateSecretChange({ ...done, changed: true });
      else updateSecretChange({ ...done, notice: noticeFor('changeSecret', outcome) });
    });
  }

  function logout(): void {
    if (screen.kind !== 'home' || screen.loggingOut) return;
    const gen = generation;
    show({ ...screen, loggingOut: true, notice: null });
    void withTimeout(transport.logout()).then((outcome) => {
      if (gen !== generation || screen.kind !== 'home') return;
      // 応答が届かなくても、ログイン状態が無効になったと分かっていれば、前の利用者の情報を、示し続けない(AUTH-26)。
      if (outcome.kind === 'ok' || isLoginRequired(outcome) || sessionEnded) showSignIn(null);
      else show({ ...screen, loggingOut: false, notice: noticeFor('logout', outcome) });
    });
  }

  return {
    getScreen: () => screen,
    subscribe(listener) {
      listeners.add(listener);
      return () => {
        listeners.delete(listener);
      };
    },
    open,
    openConfirmation,
    openReset,
    setLogin,
    login,
    setApplicationContact: (text) => setContact('application', text),
    apply: () => submitApplication('application', 'apply', (contact, lang) => transport.apply(contact, lang)),
    setRegistration,
    completeRegistration,
    setResetContact: (text) => setContact('resetApplication', text),
    applyReset: () =>
      submitApplication('resetApplication', 'applyReset', (contact, lang) => transport.applyReset(contact, lang)),
    setResetSecret,
    completeReset,
    setSecretChange,
    changeSecret,
    logout,
  };
}
