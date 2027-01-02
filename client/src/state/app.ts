// 画面とログイン状態を扱う、状態と手順(ADR-0002、ADR-0012)。Svelte と、ブラウザの通信の機能に依らない。
//
// 示す画面の種類(screens.ts)を、状態として持ち、アプリを開く手順(AUTH-23)、登録(AUTH-08、AUTH-11)、ログイン(AUTH-19)、
// 秘密の再設定(AUTH-28、AUTH-30)、連絡先の確認の完了(AUTH-51)、ログアウト(AUTH-25)、ログイン状態が無効になった時の扱い
// (AUTH-26)を担う。会話は、chat.ts が、配信の接続と、切れた後の復帰(RCN-01〜06)は、connection.ts が、ログイン済みの画面の、
// 秘密の変更、プロフィールの編集、連絡先の変更の申し込みは、account.ts が扱い、ここで、つなぐ。

import { createAccount } from './account';
import { createChat } from './chat';
import { createConnection, type Connection } from './connection';
import type { Language } from './language';
import { isLoginRequired, noticeFor, withTimeout } from './request';
import type { ApplicationScreen, LoginForm, Purpose, RegisterScreen, Screen, SignInScreen } from './screens';
import { createStore } from './store';
import type { Profile, Registration, Transport } from './types';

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
  // ログインの画面から、申し込みの画面へ移る。ログインの画面へ、戻る(AUTH-23)。どちらも、前の画面の、入力と、結果の表示を、
  // 捨てる。応答を待つ間は、移らない。
  openApplication(purpose: Purpose): void;
  returnToSignIn(): void;
  setApplicationContact(text: string): void;
  // 示している画面の種類に従って、登録か、再設定を申し込む。
  apply(): void;
  setRegistration(patch: Partial<Registration>): void;
  completeRegistration(): void;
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

export function createApp({ transport, newSendId, language }: AppDeps): App {
  // screen は、今の画面。store に置いた値と、同じである。待った後に、古い画面を読まないように、ここから読む。
  let screen: Screen = { kind: 'checking' };
  const store = createStore<Screen>(screen);

  // --- 画面に示さない値。

  // generation は、画面の世代。画面を離れるたびに進め、前の画面で送った要求の結果を、捨てる。
  let generation = 0;
  // connection は、ログイン済みの画面の(示す前を含む)、配信の接続。
  let connection: Connection | null = null;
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
    store.set(next);
  }

  // leave は、今の画面を離れる。配信の接続を閉じ、前の画面の情報を捨てて、新しい世代を返す。
  function leave(): number {
    generation += 1;
    connection?.close();
    connection = null;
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
    });
  }

  // askSignIn は、ログイン状態がない端末に、ログインの画面を示す。示す理由は、変更のための資格を持っていることだけである。
  function askSignIn(): void {
    showSignIn(pendingChange === null ? null : 'contactChangeLogin');
  }

  function open(): void {
    const gen = leave();
    show({ kind: 'checking' });
    void withTimeout(transport.currentUser()).then((outcome) => {
      if (gen !== generation) return;
      if (outcome.kind === 'ok') enter(outcome.value);
      else if (isLoginRequired(outcome)) askSignIn();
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
    // 画面を離れる時に閉じるため、離れた後に、呼ばれることはない。
    connection = createConnection({
      transport,
      meId: me.id,
      recovery: chat,
      onChange: (disconnected) => {
        if (screen.kind === 'home') show({ ...screen, disconnected });
      },
      onSessionEnded: endSession,
    });
    connection.start((opened) => {
      if (!opened) {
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
        disconnected: false,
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

  // 申し込みの画面との行き来では、変更のための資格(pendingChange)を、捨てない。戻ってログインした後に、使うためである。
  function openApplication(purpose: Purpose): void {
    if (screen.kind !== 'signIn' || screen.login.busy) return;
    leave();
    show({ kind: 'application', purpose, contact: '', busy: false, accepted: false, notice: null });
  }

  function returnToSignIn(): void {
    if (screen.kind === 'application' && !screen.busy) askSignIn();
  }

  function updateApplication(patch: Partial<Omit<ApplicationScreen, 'kind' | 'purpose'>>): void {
    if (screen.kind === 'application') show({ ...screen, ...patch });
  }

  function setApplicationContact(text: string): void {
    if (screen.kind === 'application' && !screen.busy) updateApplication({ contact: text });
  }

  // apply は、連絡先に、その時点の表示言語を添えて、申し込む(LNG-07)。
  function apply(): void {
    if (screen.kind !== 'application' || screen.busy) return;
    const gen = generation;
    const { purpose, contact } = screen;
    updateApplication({ busy: true, accepted: false, notice: null });
    const request =
      purpose === 'registration' ? transport.apply(contact, language()) : transport.applyReset(contact, language());
    void withTimeout(request).then((outcome) => {
      if (gen !== generation) return;
      if (outcome.kind === 'ok') updateApplication({ busy: false, accepted: true });
      else updateApplication({ busy: false, notice: noticeFor('apply', outcome) });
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
    getScreen: store.get,
    subscribe: store.subscribe,
    open,
    openConfirmation,
    openReset,
    openContactChange,
    setLogin,
    login,
    openApplication,
    returnToSignIn,
    setApplicationContact,
    apply,
    setRegistration,
    completeRegistration,
    setResetSecret,
    completeReset,
    confirmContactChange,
    cancelContactChange,
    logout,
  };
}
