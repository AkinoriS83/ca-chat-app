// 画面とログイン状態を扱う、状態と手順(ADR-0002、ADR-0012)。Svelte と、ブラウザの通信の機能に依らない。
//
// 示す画面の種類を、状態として持ち、アプリを開く手順(AUTH-23)、登録(AUTH-08、AUTH-11)、ログイン(AUTH-19)、
// 秘密の再設定(AUTH-28、AUTH-30)、連絡先の確認の完了(AUTH-51)、ログアウト(AUTH-25)、ログイン状態が無効になった時の扱い
// (AUTH-26)を担う。会話は、chat.ts が、ログイン済みの画面の、秘密の変更、プロフィールの編集、連絡先の変更の申し込みは、
// account.ts が扱う。

import { createAccount, type Account } from './account';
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
  // resetCompleted は、再設定が完了したこと(AUTH-30)、contactChangeLogin は、連絡先の変更を完了するには、ログインが要ること
  // (AUTH-23)である。
  reason: 'loginRequired' | 'registered' | 'resetCompleted' | 'contactChangeLogin' | null;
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
  | RegisterScreen
  | ResetScreen
  | ConfirmContactScreen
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
  // 連絡先の変更の案内の行き先を開いた。ログイン状態があれば、確認を完了する画面を示す。なければ、ログインを求め、
  // その画面でのログインの後に、示す(AUTH-23)。
  openContactChange(change: string): void;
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
  confirmContactChange(): void;
  // 連絡先の確認の完了を、やめる。資格を捨てて、ログイン済みの画面を示す。
  cancelContactChange(): void;
  logout(): void;
}

export interface AppDeps {
  transport: Transport;
  // newSendId は、送信の識別子を作る(MSG-08)。
  newSendId: () => string;
  // language は、その時点の表示言語を返す(LNG-07)。
  language: () => Language;
}

// NoticeLink は、案内の行き先が運ぶ、資格の種類と値。confirm は、確認のための資格、reset は、再設定のための資格、
// contact は、変更のための資格である。
export interface NoticeLink {
  kind: 'confirm' | 'reset' | 'contact';
  credential: string;
}

// linkFrom は、アドレスの断片から、資格の種類と値を取り出す(ADR-0012)。ない場合は、null である。
// 種類は、断片の先頭で見分ける。形式は、確かめない。正は、サーバーである。
export function linkFrom(fragment: string): NoticeLink | null {
  for (const kind of ['confirm', 'reset', 'contact'] as const) {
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
  // credential は、案内の行き先が運んだ資格(登録を続ける画面では、確認のためのもの、再設定を続ける画面では、再設定のためのもの、
  // 確認を完了する画面では、変更のためのもの)。画面を離れると、捨てる。保存領域に置かず、記録に出さない(ADR-0012)。
  let credential: string | null = null;
  // pendingChange は、確認を完了する画面を示すまで、画面を離れても捨てない、変更のための資格。ログイン状態を確かめることと、
  // ログインを、挟むためである。別の案内の行き先を開くと、捨てる。扱いは、credential と同じである。
  let pendingChange: string | null = null;
  // contactChangedOf は、連絡先を変更したことを、まだ示していない利用者の、識別する値。確認を完了した後に、配信の接続が
  // 成り立たなくても、次にログイン済みの画面を示す時に、示せるようにする。別の利用者には、示さない。
  let contactChangedOf: string | null = null;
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
    if (screen.kind === 'home') {
      screen.chat.close();
      screen.account.close();
    }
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
      if (outcome.kind === 'ok') enter(outcome.value);
      else if (isLoginRequired(outcome)) showSignIn(pendingChange === null ? null : 'contactChangeLogin');
      else show({ kind: 'incomplete' });
    });
  }

  // enter は、ログイン状態があることが分かった時に、画面を選ぶ。変更のための資格を持っていれば、確認を完了する画面を、
  // なければ、ログイン済みの画面を示す(AUTH-23)。
  function enter(me: Profile): void {
    if (pendingChange === null) {
      connect(me);
      return;
    }
    const change = pendingChange;
    pendingChange = null;
    leave();
    credential = change;
    show({ kind: 'confirmContact', me, busy: false, invalid: false, notice: null });
  }

  // connect は、配信の接続を開き、成り立った時点で、ログイン済みの画面を示す(MSG-19)。
  function connect(me: Profile): void {
    const gen = leave();
    show({ kind: 'checking' });
    const onLoginRequired = (): void => {
      if (gen === generation) endSession();
    };
    const chat = createChat({ transport, newSendId, me, onLoginRequired });
    const account = createAccount({
      transport,
      language,
      me,
      onLoginRequired,
      onProfileChanged: (changed) => {
        if (gen === generation && screen.kind === 'home') show({ ...screen, me: changed });
      },
    });
    const opening = transport.openStream(
      (delivery) => {
        if (gen === generation) chat.receive(delivery);
      },
      onLoginRequired,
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
      // 会話の一覧は、接続が成り立った後に求める。先に求めると、その間に保管されたメッセージが、並びから欠ける(CNV-10、
      // ADR-0003)。
      chat.loadList();
      const contactChanged = contactChangedOf === me.id;
      contactChangedOf = null;
      show({
        kind: 'home',
        me,
        chat,
        account,
        contactChanged,
        loggingOut: false,
        notice: null,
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
    pendingChange = null;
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
    pendingChange = null;
    credential = value;
    show({ kind: 'reset', secret: '', busy: false, invalid: false, notice: null });
  }

  function openContactChange(value: string): void {
    pendingChange = value;
    open();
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
      if (outcome.kind === 'ok') enter(outcome.value);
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

  function confirmContactChange(): void {
    if (screen.kind !== 'confirmContact' || screen.busy || screen.invalid || credential === null) return;
    const gen = generation;
    show({ ...screen, busy: true, notice: null });
    void withTimeout(transport.confirmContactChange(credential)).then((outcome) => {
      if (gen !== generation || screen.kind !== 'confirmContact') return;
      if (outcome.kind === 'ok') {
        contactChangedOf = screen.me.id;
        connect(screen.me);
        return;
      }
      if (isLoginRequired(outcome)) {
        showSignIn('loginRequired');
        return;
      }
      const notice = noticeFor('confirmContactChange', outcome);
      show({ ...screen, busy: false, notice, invalid: notice === 'contactChangeInvalid' });
    });
  }

  function cancelContactChange(): void {
    if (screen.kind === 'confirmContact' && !screen.busy) connect(screen.me);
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
    openContactChange,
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
    confirmContactChange,
    cancelContactChange,
    logout,
  };
}
