import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { createApp, type App } from './app';
import type { Language } from './language';
import type {
  ApplicationScreen,
  ConfirmContactScreen,
  HomeScreen,
  Purpose,
  RegisterScreen,
  ResetScreen,
  SignInScreen,
} from './screens';
import {
  alice,
  bob,
  carol,
  CONV,
  delivery,
  FakeTransport,
  last,
  listed,
  message,
  ok,
  rejected,
  sendIds,
  settle,
} from './testing';

// 画面とログイン状態を扱う、状態と手順のテスト。通信を、偽の実装に替え、時計を進める(ADR-0006「テストの割り当て」)。

let transport: FakeTransport;
let app: App;
// language は、その時点の表示言語。
let language: Language;

beforeEach(() => {
  vi.useFakeTimers();
  transport = new FakeTransport();
  language = 'ja';
  app = createApp({ transport, newSendId: sendIds(), language: () => language });
});

afterEach(() => {
  vi.useRealTimers();
});

function signIn(): SignInScreen {
  const screen = app.getScreen();
  if (screen.kind !== 'signIn') throw new Error(`ログインの画面でない: ${screen.kind}`);
  return screen;
}

function application(): ApplicationScreen {
  const screen = app.getScreen();
  if (screen.kind !== 'application') throw new Error(`申し込みの画面でない: ${screen.kind}`);
  return screen;
}

function register(): RegisterScreen {
  const screen = app.getScreen();
  if (screen.kind !== 'register') throw new Error(`登録を続ける画面でない: ${screen.kind}`);
  return screen;
}

function reset(): ResetScreen {
  const screen = app.getScreen();
  if (screen.kind !== 'reset') throw new Error(`再設定を続ける画面でない: ${screen.kind}`);
  return screen;
}

function confirmContact(): ConfirmContactScreen {
  const screen = app.getScreen();
  if (screen.kind !== 'confirmContact') throw new Error(`確認を完了する画面でない: ${screen.kind}`);
  return screen;
}

function home(): HomeScreen {
  const screen = app.getScreen();
  if (screen.kind !== 'home') throw new Error(`ログイン済みの画面でない: ${screen.kind}`);
  return screen;
}

// ログイン状態がない端末で、アプリを開いた状態にする。
async function openSignedOut(): Promise<void> {
  app.open();
  last(transport.currentUsers).response.reply(rejected('login_required'));
  await settle();
}

// ログイン状態がない端末で、申し込みの画面へ移った状態にする。
async function openApplication(purpose: Purpose): Promise<void> {
  await openSignedOut();
  app.openApplication(purpose);
}

// Alice のログイン状態がある端末で、アプリを開いた状態にする。
async function openAsAlice(): Promise<void> {
  app.open();
  last(transport.currentUsers).response.reply(ok(alice));
  await settle();
  last(transport.streams).opened.reply(ok(null));
  await settle();
}

// Bob との会話を開き、本文を入力した状態にする。
async function openBobWithDraft(): Promise<void> {
  const { chat } = home();
  chat.setHandle('bob');
  chat.find();
  last(transport.finds).response.reply(ok({ partner: bob, conversationId: CONV }));
  await settle();
  last(transport.histories).response.reply(ok({ messages: [message(1)], hasMore: false }));
  await settle();
  chat.setDraft('入力中の本文');
}

describe('アプリを開く(AUTH-23)', () => {
  it('ログイン状態があれば、配信の接続が成り立った時点で、ログイン済みの画面を示す', async () => {
    app.open();
    expect(app.getScreen()).toEqual({ kind: 'checking' });
    expect(transport.streams).toHaveLength(0);

    last(transport.currentUsers).response.reply(ok(alice));
    await settle();
    expect(app.getScreen()).toEqual({ kind: 'checking' });
    expect(transport.streams).toHaveLength(1);

    last(transport.streams).opened.reply(ok(null));
    await settle();
    expect(home()).toMatchObject({ me: alice, loggingOut: false, notice: null });
  });

  it('ログイン状態がなければ、ログインの画面を、理由を添えずに示す', async () => {
    await openSignedOut();
    expect(signIn()).toMatchObject({ reason: null, login: { contact: '', secret: '', notice: null } });
    expect(transport.streams).toHaveLength(0);
  });

  it.each([
    ['失敗', { kind: 'failed' } as const],
    ['到達できない', { kind: 'unreachable' } as const],
    ['ほかの拒否', rejected('forbidden')],
  ])('確かめられなかった場合(%s)は、そのことを示し、やり直せる', async (_label, result) => {
    app.open();
    last(transport.currentUsers).response.reply(result);
    await settle();
    expect(app.getScreen()).toEqual({ kind: 'incomplete' });

    await openAsAlice();
    expect(home().me).toEqual(alice);
  });

  it('10秒のうちに、応答が届かない場合も、同じである。後に届いた応答で、表示を変えない(CMN-08)', async () => {
    app.open();
    await vi.advanceTimersByTimeAsync(9_999);
    expect(app.getScreen()).toEqual({ kind: 'checking' });
    await vi.advanceTimersByTimeAsync(1);
    expect(app.getScreen()).toEqual({ kind: 'incomplete' });

    last(transport.currentUsers).response.reply(ok(alice));
    await settle();
    expect(app.getScreen()).toEqual({ kind: 'incomplete' });
    expect(transport.streams).toHaveLength(0);
  });

  it('配信の接続が成り立たない場合は、接続を閉じ、そのことを示す', async () => {
    app.open();
    last(transport.currentUsers).response.reply(ok(alice));
    await settle();
    last(transport.streams).opened.reply({ kind: 'unreachable' });
    await settle();
    expect(app.getScreen()).toEqual({ kind: 'incomplete' });
    expect(last(transport.streams).closed).toBe(true);
  });

  it('10秒のうちに成り立たなかった接続を、閉じる。その後に成り立っても、表示を変えない(CMN-08)', async () => {
    app.open();
    last(transport.currentUsers).response.reply(ok(alice));
    await vi.advanceTimersByTimeAsync(9_999);
    expect(last(transport.streams).closed).toBe(false);
    await vi.advanceTimersByTimeAsync(1);
    expect(app.getScreen()).toEqual({ kind: 'incomplete' });
    expect(last(transport.streams).closed).toBe(true);

    last(transport.streams).opened.reply(ok(null));
    await settle();
    expect(app.getScreen()).toEqual({ kind: 'incomplete' });
  });
});

describe('会話の一覧の取得と、配信の接続の順(CNV-08、CNV-10)', () => {
  it('配信の接続が成り立った後に、一覧を求める', async () => {
    app.open();
    last(transport.currentUsers).response.reply(ok(alice));
    await settle();
    expect(transport.streams).toHaveLength(1);
    expect(transport.lists).toHaveLength(0);

    last(transport.streams).opened.reply(ok(null));
    await settle();
    expect(transport.lists).toHaveLength(1);
    expect(last(transport.lists).after).toBeNull();
    expect(home().chat.getState().list).toMatchObject({ loading: true, hasMore: null });
  });

  it('接続が成り立たない場合は、求めない', async () => {
    app.open();
    last(transport.currentUsers).response.reply(ok(alice));
    await settle();
    last(transport.streams).opened.reply({ kind: 'unreachable' });
    await settle();
    expect(transport.lists).toHaveLength(0);
  });

  it.each(['一覧', '続き', '1件分'])('%s の要求が、AUTH-03 で拒否された場合は、一覧を捨てて、ログインを求める(AUTH-26)', async (which) => {
    await openAsAlice();
    const { chat } = home();
    if (which !== '一覧') {
      last(transport.lists).response.reply(ok({ conversations: [listed(bob, 1)], next: 'next-1' }));
      await settle();
    }
    if (which === '続き') chat.loadMoreList();
    if (which === '1件分') {
      last(transport.streams).deliver(delivery(message(1, { conversationId: 'conv-alice-carol' }), [alice.id, carol.id]));
      last(transport.listed).response.reply(rejected('login_required'));
    } else {
      last(transport.lists).response.reply(rejected('login_required'));
    }
    await settle();
    expect(signIn().reason).toBe('loginRequired');
    expect(chat.getState().list).toEqual({ conversations: [], loading: false, hasMore: null, failed: false });
  });
});

describe('申し込みの画面との行き来(AUTH-23、AUTH-08、AUTH-28)', () => {
  const empty = { contact: '', busy: false, accepted: false, notice: null };

  it.each(['registration', 'reset'] as const)('ログインの画面から、%s の申し込みの画面へ移り、戻る。入力と結果は、残らない', async (purpose) => {
    await openSignedOut();
    app.setLogin({ contact: 'a@example.com', secret: 'secret' });
    app.login();
    last(transport.logins).response.reply(rejected('login_failed'));
    await settle();
    app.setLogin({ secret: 'secret' });

    app.openApplication(purpose);
    expect(application()).toEqual({ kind: 'application', purpose, ...empty });
    app.setApplicationContact('b@example.com');
    app.apply();
    last(purpose === 'registration' ? transport.applications : transport.resetApplications).response.reply(ok(null));
    await settle();
    expect(application().accepted).toBe(true);

    app.returnToSignIn();
    expect(signIn()).toEqual({
      kind: 'signIn',
      reason: null,
      login: { contact: '', secret: '', busy: false, notice: null },
    });
    app.openApplication(purpose);
    expect(application()).toEqual({ kind: 'application', purpose, ...empty });
  });

  it('ログインの画面が示していた理由は、戻った後に、示さない', async () => {
    await openAsAlice();
    last(transport.streams).endSession();
    expect(signIn().reason).toBe('loginRequired');
    app.openApplication('registration');
    app.returnToSignIn();
    expect(signIn().reason).toBeNull();
  });

  it('変更のための資格を持っていれば、移って戻っても、理由を示し、ログインの後に、確認を完了する画面を示す', async () => {
    app.openContactChange('change-1');
    last(transport.currentUsers).response.reply(rejected('login_required'));
    await settle();
    expect(signIn().reason).toBe('contactChangeLogin');
    app.openApplication('reset');
    expect(application().purpose).toBe('reset');
    app.returnToSignIn();
    expect(signIn().reason).toBe('contactChangeLogin');

    app.login();
    last(transport.logins).response.reply(ok(alice));
    await settle();
    app.confirmContactChange();
    expect(last(transport.confirmations).change).toBe('change-1');
  });

  it('ログインの応答を待つ間は、移らない', async () => {
    await openSignedOut();
    app.login();
    app.openApplication('registration');
    expect(signIn().login.busy).toBe(true);
    last(transport.logins).response.reply({ kind: 'failed' });
    await settle();
    app.openApplication('registration');
    expect(application().purpose).toBe('registration');
  });

  it('申し込みの応答を待つ間は、戻らない', async () => {
    await openApplication('registration');
    app.apply();
    app.returnToSignIn();
    expect(application().busy).toBe(true);
    last(transport.applications).response.reply({ kind: 'failed' });
    await settle();
    app.returnToSignIn();
    expect(signIn().reason).toBeNull();
  });

  it('ログインの画面のほかからは、移らず、申し込みの画面のほかからは、戻らない', async () => {
    await openAsAlice();
    app.openApplication('registration');
    app.returnToSignIn();
    expect(home().me).toEqual(alice);
    app.openConfirmation('token-1');
    app.openApplication('registration');
    app.returnToSignIn();
    expect(register().busy).toBe(false);
  });

  it('申し込みの画面は、前の画面の、配信の接続の終わりが伝わっても、替わらない(AUTH-26)', async () => {
    await openAsAlice();
    const stream = last(transport.streams);
    app.logout();
    last(transport.logouts).response.reply(ok(null));
    await settle();
    app.openApplication('reset');
    app.setApplicationContact('a@example.com');
    stream.endSession();
    await settle();
    expect(application()).toMatchObject({ purpose: 'reset', contact: 'a@example.com' });
  });
});

describe.each([
  { purpose: 'registration', name: '登録の申し込み(AUTH-08)' },
  { purpose: 'reset', name: '再設定の申し込み(AUTH-28)' },
] as const)('$name', ({ purpose }) => {
  // requests は、その種類の申し込みの要求、others は、もう一方の要求である。
  const requests = () => (purpose === 'registration' ? transport.applications : transport.resetApplications);
  const others = () => (purpose === 'registration' ? transport.resetApplications : transport.applications);

  it('申し込むと、案内を送ったことを示す。応答を待つ間は、次の申し込みと、書き換えを、受け付けない', async () => {
    await openApplication(purpose);
    // 連絡先は、送る前に、検証も、書き換えもしない。
    app.setApplicationContact(' A@example.com');
    app.apply();
    app.apply();
    app.setApplicationContact('b@example.com');
    expect(requests()).toHaveLength(1);
    expect(last(requests()).contact).toBe(' A@example.com');
    expect(application()).toMatchObject({ contact: ' A@example.com', busy: true, accepted: false });

    last(requests()).response.reply(ok(null));
    await settle();
    expect(application()).toMatchObject({ busy: false, accepted: true, notice: null });
    expect(others()).toHaveLength(0);
  });

  it('申し込みに、その時点の表示言語を添える(LNG-07)', async () => {
    await openApplication(purpose);
    app.apply();
    expect(last(requests()).language).toBe('ja');
    last(requests()).response.reply(ok(null));
    await settle();

    language = 'en';
    app.apply();
    expect(application().accepted).toBe(false);
    expect(requests()).toHaveLength(2);
    expect(last(requests()).language).toBe('en');
  });

  it.each([
    [rejected('invalid_input'), 'contactInvalid'],
    [rejected('rate_limited'), 'tryLater'],
    [rejected('unreadable'), 'incomplete'],
    [{ kind: 'failed' } as const, 'incomplete'],
    [{ kind: 'unreachable' } as const, 'incomplete'],
  ])('完了しなかった場合は、理由を示す(%#)', async (result, notice) => {
    await openApplication(purpose);
    app.setApplicationContact('a');
    app.apply();
    last(requests()).response.reply(result);
    await settle();
    expect(application()).toEqual({ kind: 'application', purpose, contact: 'a', busy: false, accepted: false, notice });
  });
});

describe('登録の完了(AUTH-11)', () => {
  const input = { handle: 'alice', displayName: 'Alice', secret: 'alice-secret-value' };

  it('行き先から開くと、ログイン状態を確かめずに、登録を続ける画面を示し、完了すると、ログインを求める', async () => {
    app.openConfirmation('token-1');
    expect(transport.currentUsers).toHaveLength(0);
    expect(register()).toMatchObject({ busy: false, invalid: false, notice: null, errors: {} });

    app.setRegistration(input);
    app.completeRegistration();
    app.completeRegistration();
    expect(transport.registrations).toHaveLength(1);
    expect(last(transport.registrations)).toMatchObject({ confirmation: 'token-1', input });

    last(transport.registrations).response.reply(ok(null));
    await settle();
    expect(signIn()).toMatchObject({ reason: 'registered', login: { contact: '', secret: '' } });
    // ログイン状態は、与えられない。
    expect(transport.currentUsers).toHaveLength(0);
    expect(transport.streams).toHaveLength(0);
  });

  it('資格を、画面に示す状態に、含めない', () => {
    app.openConfirmation('token-1');
    expect(JSON.stringify(app.getScreen())).not.toContain('token-1');
  });

  it('正しくない項目を、理由とともに示し、識別名と表示名を保つ。同じ資格で、やり直せる(AUTH-16)', async () => {
    app.openConfirmation('token-1');
    app.setRegistration({ ...input, handle: 'Ab', displayName: '' });
    app.completeRegistration();
    const fields = { handle: 'too_short', displayName: 'empty', secret: 'too_long' } as const;
    last(transport.registrations).response.reply({ kind: 'rejected', code: 'profile_invalid', fields });
    await settle();
    expect(register()).toMatchObject({
      input: { handle: 'Ab', displayName: '', secret: '' },
      busy: false,
      invalid: false,
      notice: null,
      errors: fields,
    });

    app.setRegistration(input);
    app.completeRegistration();
    expect(register().errors).toEqual({});
    expect(last(transport.registrations)).toMatchObject({ confirmation: 'token-1', input });
  });

  it.each([
    [rejected('handle_taken'), 'handleTaken'],
    [rejected('rate_limited'), 'tryLater'],
    // 項目ごとの理由を、読めなかった場合。
    [rejected('profile_invalid'), 'incomplete'],
    [{ kind: 'failed' } as const, 'incomplete'],
    [{ kind: 'unreachable' } as const, 'incomplete'],
  ])('完了しなかった場合は、理由を示し、識別名と表示名を保ち、秘密を空にする(%#)', async (result, notice) => {
    app.openConfirmation('token-1');
    app.setRegistration(input);
    app.completeRegistration();
    last(transport.registrations).response.reply(result);
    await settle();
    expect(register()).toMatchObject({ input: { ...input, secret: '' }, invalid: false, notice, errors: {} });
  });

  it('案内が無効である場合は、そのことを示し、以後、入力を受け付けない(AUTH-15)', async () => {
    app.openConfirmation('token-1');
    app.setRegistration(input);
    app.completeRegistration();
    last(transport.registrations).response.reply(rejected('confirmation_invalid'));
    await settle();
    expect(register()).toMatchObject({
      input: { ...input, secret: '' },
      invalid: true,
      notice: 'confirmationInvalid',
    });

    app.setRegistration({ handle: 'other' });
    app.completeRegistration();
    expect(register().input.handle).toBe('alice');
    expect(transport.registrations).toHaveLength(1);

    // 別の案内の行き先を開けば、入力できる。
    app.openConfirmation('token-2');
    expect(register()).toMatchObject({ input: { handle: '', displayName: '', secret: '' }, invalid: false, notice: null });
  });

  it('応答を待つ間に、別の行き先を開くと、前の結果を捨てる', async () => {
    app.openConfirmation('token-1');
    app.setRegistration(input);
    app.completeRegistration();
    app.openConfirmation('token-2');
    last(transport.registrations).response.reply(ok(null));
    await settle();
    expect(register().input.handle).toBe('');
  });

  it('ログイン済みの画面で、行き先を開くと、接続を閉じて、登録を続ける画面に替える。ログアウトは、しない', async () => {
    await openAsAlice();
    await openBobWithDraft();
    app.openConfirmation('token-1');
    expect(register().input.handle).toBe('');
    expect(last(transport.streams).closed).toBe(true);
    expect(transport.logouts).toHaveLength(0);

    // 閉じた接続から、終わりが伝わっても、替わらない。
    last(transport.streams).endSession();
    expect(app.getScreen().kind).toBe('register');
  });

  it('確かめている間に、行き先を開くと、確かめた結果を捨てる', async () => {
    app.open();
    app.openConfirmation('token-1');
    last(transport.currentUsers).response.reply(ok(alice));
    await settle();
    expect(app.getScreen().kind).toBe('register');
    expect(transport.streams).toHaveLength(0);
  });
});

describe('再設定の完了(AUTH-30)', () => {
  it('行き先から開くと、ログイン状態を確かめずに、再設定を続ける画面を示し、完了すると、ログインを求める', async () => {
    app.openReset('token-1');
    expect(transport.currentUsers).toHaveLength(0);
    expect(reset()).toEqual({ kind: 'reset', secret: '', busy: false, invalid: false, notice: null });

    language = 'en';
    app.setResetSecret(' new secret ');
    app.completeReset();
    app.completeReset();
    app.setResetSecret('other');
    expect(transport.resets).toHaveLength(1);
    expect(last(transport.resets)).toMatchObject({ reset: 'token-1', secret: ' new secret ', language: 'en' });
    // 資格を、画面に示す状態に、含めない。
    expect(JSON.stringify(app.getScreen())).not.toContain('token-1');

    last(transport.resets).response.reply(ok(null));
    await settle();
    expect(signIn()).toMatchObject({ reason: 'resetCompleted', login: { contact: '', secret: '' } });
    // ログイン状態は、与えられない。
    expect(transport.currentUsers).toHaveLength(0);
    expect(transport.streams).toHaveLength(0);
  });

  it.each([
    [rejected('secret_too_short'), 'secretTooShort'],
    [rejected('secret_too_long'), 'secretTooLong'],
    [rejected('secret_unchanged'), 'secretUnchanged'],
    [rejected('rate_limited'), 'tryLater'],
    [rejected('invalid_input'), 'incomplete'],
    [{ kind: 'failed' } as const, 'incomplete'],
    [{ kind: 'unreachable' } as const, 'incomplete'],
  ])('完了しなかった場合は、理由を示し、入力を空にする。同じ資格で、やり直せる(%#)', async (result, notice) => {
    app.openReset('token-1');
    app.setResetSecret('secret-1');
    app.completeReset();
    last(transport.resets).response.reply(result);
    await settle();
    expect(reset()).toEqual({ kind: 'reset', secret: '', busy: false, invalid: false, notice });

    app.setResetSecret('secret-2');
    app.completeReset();
    expect(reset().notice).toBeNull();
    expect(last(transport.resets)).toMatchObject({ reset: 'token-1', secret: 'secret-2' });
  });

  it('案内が無効である場合は、そのことを示し、以後、入力を受け付けない(AUTH-34)', async () => {
    app.openReset('token-1');
    app.setResetSecret('secret-1');
    app.completeReset();
    last(transport.resets).response.reply(rejected('reset_invalid'));
    await settle();
    expect(reset()).toEqual({ kind: 'reset', secret: '', busy: false, invalid: true, notice: 'resetInvalid' });
    app.setResetSecret('secret-2');
    app.completeReset();
    expect(reset().secret).toBe('');
    expect(transport.resets).toHaveLength(1);

    // 別の案内の行き先を開けば、入力できる。
    app.openReset('token-2');
    expect(reset()).toMatchObject({ invalid: false, notice: null });
  });

  it('ログイン済みの画面で、行き先を開くと、接続を閉じ、前の画面の情報を捨てる。ログアウトは、しない', async () => {
    await openAsAlice();
    await openBobWithDraft();
    const { chat } = home();
    app.openReset('token-1');
    expect(app.getScreen().kind).toBe('reset');
    expect(last(transport.streams).closed).toBe(true);
    expect(chat.getState().conversation).toBeNull();
    expect(transport.logouts).toHaveLength(0);
  });

  it('登録を続ける画面と、互いに替わり、前の画面の結果と、資格を捨てる', async () => {
    app.openConfirmation('confirm-1');
    app.completeRegistration();
    app.openReset('reset-1');
    last(transport.registrations).response.reply(ok(null));
    await settle();
    expect(app.getScreen().kind).toBe('reset');
    app.completeReset();
    expect(last(transport.resets).reset).toBe('reset-1');

    app.openConfirmation('confirm-2');
    last(transport.resets).response.reply(ok(null));
    await settle();
    expect(app.getScreen().kind).toBe('register');
    app.completeRegistration();
    expect(last(transport.registrations).confirmation).toBe('confirm-2');
  });
});

describe('ログイン済みの画面の、秘密の変更(AUTH-36)', () => {
  it('ログイン状態が無効であれば、情報を捨てて、ログインを求める(AUTH-26)', async () => {
    await openAsAlice();
    const { account } = home();
    account.openEdit('secret');
    account.setSecretChange({ current: 'old', next: 'new' });
    account.changeSecret();
    last(transport.changes).response.reply(rejected('login_required'));
    await settle();
    expect(signIn().reason).toBe('loginRequired');
    expect(last(transport.streams).closed).toBe(true);
    expect(account.getState().edit).toBeNull();
  });

  it('応答を待つ間に、画面が替わると、結果を捨てる', async () => {
    await openAsAlice();
    const { account } = home();
    account.openEdit('secret');
    account.changeSecret();
    last(transport.streams).endSession();
    last(transport.changes).response.reply(ok(null));
    await settle();
    expect(signIn().reason).toBe('loginRequired');
    expect(account.getState().edit).toBeNull();
  });
});

describe('ログイン済みの画面の、プロフィールの編集と、連絡先の変更の申し込み(AUTH-43、AUTH-49)', () => {
  it('編集すると、ログインしている利用者が、変更後の値になる。会話と、配信の接続は、変わらない(AUTH-44)', async () => {
    await openAsAlice();
    await openBobWithDraft();
    const { account, chat } = home();
    const changed = { ...alice, displayName: '新しい名前' };
    account.openEdit('profile');
    account.setProfile({ displayName: changed.displayName });
    account.editProfile();
    last(transport.edits).response.reply(ok(changed));
    await settle();
    expect(home()).toMatchObject({ me: changed, contactChanged: false });
    // 会話と、ログイン済みの画面の部分は、作り直さない。
    expect(home().chat).toBe(chat);
    expect(home().account).toBe(account);
    expect(chat.getState().conversation?.draft).toBe('入力中の本文');
    expect(last(transport.streams).closed).toBe(false);
  });

  it('相手を特定し直して、会話を開くと、その時点のプロフィールになる(AUTH-44)', async () => {
    await openAsAlice();
    await openBobWithDraft();
    const { chat } = home();
    const renamed = { ...bob, handle: 'bob2', displayName: '新しい Bob' };
    chat.setHandle('bob2');
    chat.find();
    last(transport.finds).response.reply(ok({ partner: renamed, conversationId: CONV }));
    await settle();
    expect(chat.getState().conversation?.partner).toEqual(renamed);
  });

  it.each(['edit', 'contact'] as const)('ログイン状態が無効であれば(%s)、ログインを求める(AUTH-26)', async (operation) => {
    await openAsAlice();
    const { account } = home();
    if (operation === 'edit') {
      account.openEdit('profile');
      account.setProfile({ handle: 'alice2' });
      account.editProfile();
      last(transport.edits).response.reply(rejected('login_required'));
    } else {
      account.openEdit('contact');
      account.applyContactChange();
      last(transport.contactChanges).response.reply(rejected('login_required'));
    }
    await settle();
    expect(signIn().reason).toBe('loginRequired');
    expect(last(transport.streams).closed).toBe(true);
    // 前の利用者の情報を、残さない。
    expect(account.getState().edit).toBeNull();
  });
});

describe('連絡先の確認の完了(AUTH-51、AUTH-23)', () => {
  // Alice のログイン状態がある端末で、連絡先の変更の案内の行き先を開いた状態にする。
  async function openChangeAsAlice(change = 'change-1'): Promise<void> {
    app.openContactChange(change);
    last(transport.currentUsers).response.reply(ok(alice));
    await settle();
  }

  it('ログイン状態があれば、確認を完了する画面を、ログインしている利用者とともに示し、完了すると、ログイン済みの画面を示す', async () => {
    app.openContactChange('change-1');
    expect(app.getScreen()).toEqual({ kind: 'checking' });
    last(transport.currentUsers).response.reply(ok(alice));
    await settle();
    expect(confirmContact()).toEqual({ kind: 'confirmContact', me: alice, busy: false, invalid: false, notice: null });
    // 開いただけでは、完了を求めない。配信の接続も、開かない。
    expect(transport.confirmations).toHaveLength(0);
    expect(transport.streams).toHaveLength(0);

    app.confirmContactChange();
    app.confirmContactChange();
    app.cancelContactChange();
    expect(transport.confirmations).toHaveLength(1);
    expect(last(transport.confirmations).change).toBe('change-1');
    expect(confirmContact().busy).toBe(true);

    last(transport.confirmations).response.reply(ok(null));
    await settle();
    last(transport.streams).opened.reply(ok(null));
    await settle();
    expect(home()).toMatchObject({ me: alice, contactChanged: true });

    // 資格は、残らない。アプリを開き直しても、確認を完了する画面に、ならない。
    await openAsAlice();
    expect(home().contactChanged).toBe(false);
  });

  // 確認を完了し、その後の配信の接続が、成り立たなかった状態にする。
  async function changeWithoutStream(): Promise<void> {
    await openChangeAsAlice();
    app.confirmContactChange();
    last(transport.confirmations).response.reply(ok(null));
    await settle();
    last(transport.streams).opened.reply({ kind: 'unreachable' });
    await settle();
    expect(app.getScreen()).toEqual({ kind: 'incomplete' });
  }

  it('完了の後に、配信の接続が成り立たなくても、次に示すログイン済みの画面で、1度だけ、変更したことを示す', async () => {
    await changeWithoutStream();
    await openAsAlice();
    expect(home().contactChanged).toBe(true);
    await openAsAlice();
    expect(home().contactChanged).toBe(false);
  });

  it.each([
    [alice, true],
    [bob, false],
  ])('接続が成り立たなかった後に、ログインし直した場合は、変更した利用者にだけ、示す(%#)', async (person, shown) => {
    await changeWithoutStream();
    await openSignedOut();
    app.login();
    last(transport.logins).response.reply(ok(person));
    await settle();
    last(transport.streams).opened.reply(ok(null));
    await settle();
    expect(home()).toMatchObject({ me: person, contactChanged: shown });
  });

  it('ログイン状態がなければ、ログインを求め、ログインの後に、確認を完了する画面を示す', async () => {
    app.openContactChange('change-1');
    last(transport.currentUsers).response.reply(rejected('login_required'));
    await settle();
    expect(signIn().reason).toBe('contactChangeLogin');
    // ログインに失敗しても、資格は、残る。
    app.login();
    last(transport.logins).response.reply(rejected('login_failed'));
    await settle();
    app.login();
    last(transport.logins).response.reply(ok(alice));
    await settle();
    expect(confirmContact().me).toEqual(alice);
    app.confirmContactChange();
    expect(last(transport.confirmations).change).toBe('change-1');
  });

  it('アプリを開く手順が、完了しなかった場合も、やり直すと、確認を完了する画面を示す', async () => {
    app.openContactChange('change-1');
    last(transport.currentUsers).response.reply({ kind: 'unreachable' });
    await settle();
    expect(app.getScreen()).toEqual({ kind: 'incomplete' });
    app.open();
    last(transport.currentUsers).response.reply(ok(alice));
    await settle();
    app.confirmContactChange();
    expect(last(transport.confirmations).change).toBe('change-1');
  });

  it('資格を、画面に示す状態に、含めない', async () => {
    const seen: string[] = [];
    app.subscribe((screen) => seen.push(JSON.stringify(screen)));
    app.openContactChange('change-1');
    last(transport.currentUsers).response.reply(rejected('login_required'));
    await settle();
    app.login();
    last(transport.logins).response.reply(ok(alice));
    await settle();
    app.confirmContactChange();
    expect(seen.length).toBeGreaterThan(3);
    expect(seen.join()).not.toContain('change-1');
  });

  it('案内が無効である場合は、そのことを示し、以後、完了を受け付けない。やめると、ログイン済みの画面を示す(AUTH-57)', async () => {
    await openChangeAsAlice();
    app.confirmContactChange();
    last(transport.confirmations).response.reply(rejected('contact_change_invalid'));
    await settle();
    expect(confirmContact()).toMatchObject({ busy: false, invalid: true, notice: 'contactChangeInvalid' });
    app.confirmContactChange();
    expect(transport.confirmations).toHaveLength(1);

    app.cancelContactChange();
    last(transport.streams).opened.reply(ok(null));
    await settle();
    expect(home()).toMatchObject({ me: alice, contactChanged: false });
  });

  it.each([
    [rejected('rate_limited'), 'tryLater'],
    [{ kind: 'failed' } as const, 'incomplete'],
    [{ kind: 'unreachable' } as const, 'incomplete'],
  ])('完了しなかった場合は、理由を示し、同じ資格で、やり直せる(%#)', async (result, notice) => {
    await openChangeAsAlice();
    app.confirmContactChange();
    last(transport.confirmations).response.reply(result);
    await settle();
    expect(confirmContact()).toMatchObject({ busy: false, invalid: false, notice });
    app.confirmContactChange();
    expect(confirmContact().notice).toBeNull();
    expect(transport.confirmations.map(({ change }) => change)).toEqual(['change-1', 'change-1']);
  });

  it('ログイン状態が無効であれば、資格を捨てて、ログインを求める(AUTH-26)', async () => {
    await openChangeAsAlice();
    app.confirmContactChange();
    last(transport.confirmations).response.reply(rejected('login_required'));
    await settle();
    expect(signIn().reason).toBe('loginRequired');
    app.login();
    last(transport.logins).response.reply(ok(alice));
    await settle();
    last(transport.streams).opened.reply(ok(null));
    await settle();
    expect(home().contactChanged).toBe(false);
  });

  it('ログイン済みの画面で、行き先を開くと、接続を閉じ、会話を示すのをやめる。ログアウトは、しない', async () => {
    await openAsAlice();
    await openBobWithDraft();
    const { chat } = home();
    await openChangeAsAlice();
    expect(confirmContact().me).toEqual(alice);
    expect(last(transport.streams).closed).toBe(true);
    expect(chat.getState().conversation).toBeNull();
    expect(transport.logouts).toHaveLength(0);
  });

  it('別の案内の行き先を開くと、前の資格を捨てる', async () => {
    // 後の、連絡先の変更の案内。
    await openChangeAsAlice('change-1');
    app.confirmContactChange();
    await openChangeAsAlice('change-2');
    last(transport.confirmations).response.reply(ok(null));
    await settle();
    expect(confirmContact().busy).toBe(false);
    app.confirmContactChange();
    expect(last(transport.confirmations).change).toBe('change-2');

    // ほかの種類の案内。ログインを求める画面で、待っている間でも、同じである。
    for (const openOther of [() => app.openConfirmation('confirm-1'), () => app.openReset('reset-1')]) {
      app.openContactChange('change-3');
      last(transport.currentUsers).response.reply(rejected('login_required'));
      await settle();
      openOther();
      await openAsAlice();
      expect(home().contactChanged).toBe(false);
    }
  });
});

describe('ログイン(AUTH-19)', () => {
  it('成功すると、配信の接続を開いて、ログイン済みの画面を示す', async () => {
    await openSignedOut();
    app.setLogin({ contact: 'A@example.com' });
    app.setLogin({ secret: ' secret ' });
    app.login();
    app.login();
    expect(transport.logins).toHaveLength(1);
    expect(last(transport.logins)).toMatchObject({ contact: 'A@example.com', secret: ' secret ' });

    last(transport.logins).response.reply(ok(alice));
    await settle();
    expect(app.getScreen()).toEqual({ kind: 'checking' });
    last(transport.streams).opened.reply(ok(null));
    await settle();
    expect(home().me).toEqual(alice);
    // ログイン状態を、確かめ直さない。
    expect(transport.currentUsers).toHaveLength(1);
  });

  it.each([
    [rejected('invalid_input'), 'loginRejected'],
    [rejected('login_blocked'), 'tryLater'],
    [rejected('login_failed'), 'loginFailed'],
    [rejected('unreadable'), 'incomplete'],
    [{ kind: 'failed' } as const, 'incomplete'],
    [{ kind: 'unreachable' } as const, 'incomplete'],
  ])('完了しなかった場合は、理由を示し、連絡先を保ち、秘密を空にする(%#)', async (result, notice) => {
    await openSignedOut();
    app.setLogin({ contact: 'a@example.com', secret: 'secret' });
    app.login();
    last(transport.logins).response.reply(result);
    await settle();
    expect(signIn().login).toEqual({ contact: 'a@example.com', secret: '', busy: false, notice });
  });

  it('ログインの後の、配信の接続が、完了しなかった場合は、アプリを開く手順を、やり直せる', async () => {
    await openSignedOut();
    app.login();
    last(transport.logins).response.reply(ok(alice));
    await settle();
    last(transport.streams).opened.reply({ kind: 'unreachable' });
    await settle();
    expect(app.getScreen()).toEqual({ kind: 'incomplete' });

    app.open();
    expect(transport.currentUsers).toHaveLength(2);
  });
});

describe('ログイン状態が無効になった時(AUTH-26)', () => {
  it('配信の接続から、終わりが伝わると、ログインを求める表示に替え、前の利用者の情報と、入力中の本文を捨てる', async () => {
    await openAsAlice();
    await openBobWithDraft();
    const { chat } = home();

    last(transport.streams).endSession();
    expect(signIn()).toMatchObject({ reason: 'loginRequired', login: { contact: '', secret: '' } });
    expect(last(transport.streams).closed).toBe(true);
    expect(chat.getState()).toEqual({
      list: { conversations: [], loading: false, hasMore: null, failed: false },
      handle: '',
      finding: false,
      findNotice: null,
      conversation: null,
    });
  });

  it('送信が、AUTH-03 で拒否された場合も、同じである。入力された本文を、保たない', async () => {
    await openAsAlice();
    await openBobWithDraft();
    const { chat } = home();
    chat.send();
    last(transport.sends).response.reply(rejected('login_required'));
    await settle();
    expect(signIn().reason).toBe('loginRequired');
    expect(last(transport.streams).closed).toBe(true);
    expect(chat.getState().conversation).toBeNull();
  });

  it.each(['find', 'history', 'older'] as const)('ほかの要求(%s)が拒否された場合も、同じである', async (operation) => {
    await openAsAlice();
    const { chat } = home();
    chat.find();
    if (operation !== 'find') {
      last(transport.finds).response.reply(ok({ partner: bob, conversationId: CONV }));
      await settle();
    }
    if (operation === 'older') {
      last(transport.histories).response.reply(ok({ messages: [message(51)], hasMore: true }));
      await settle();
      chat.loadOlder();
    }
    const response = operation === 'find' ? last(transport.finds).response : last(transport.histories).response;
    response.reply(rejected('login_required'));
    await settle();
    expect(signIn().reason).toBe('loginRequired');
  });

  // 成功の結果も、AUTH-03 の拒否も、捨てる。拒否で、次のログインの画面を、替えない。
  it.each([
    ['成功', ok({ partner: bob, conversationId: CONV })],
    ['AUTH-03 の拒否', rejected('login_required')],
  ])('応答を待っていた要求の結果(%s)と、後から届いた内容を捨て、次のログインの画面に、持ち越さない', async (_, stale) => {
    await openAsAlice();
    const old = home().chat;
    old.find();
    const stream = last(transport.streams);
    stream.endSession();

    app.login();
    last(transport.logins).response.reply(ok(carol));
    await settle();
    last(transport.streams).opened.reply(ok(null));
    await settle();

    last(transport.finds).response.reply(stale);
    stream.deliver(delivery(message(1)));
    stream.endSession();
    await settle();
    expect(home().me).toEqual(carol);
    expect(home().chat.getState()).toMatchObject({ conversation: null });
    expect(old.getState().conversation).toBeNull();
  });

  it('ログイン済みでない画面では、終わりが伝わっても、替わらない', async () => {
    await openAsAlice();
    const stream = last(transport.streams);
    app.logout();
    last(transport.logouts).response.reply(ok(null));
    await settle();
    app.setLogin({ contact: 'a@example.com' });

    stream.endSession();
    await settle();
    expect(signIn()).toMatchObject({ reason: null, login: { contact: 'a@example.com' } });
  });
});

// 配信の接続が切れ、次の試みで、接続が成り立って、復帰の取得を求めた状態にする。
async function loseAndReconnect(): Promise<void> {
  last(transport.streams).disconnect();
  await vi.advanceTimersByTimeAsync(1_000);
  last(transport.streams).opened.reply(ok(null));
  await settle();
}

describe('配信の接続が切れた時(RCN-01〜07)', () => {
  it('切れていることを示し、一覧、会話、入力中の本文を保つ。取得し直し、同じ利用者と確かめると、示すのをやめる', async () => {
    await openAsAlice();
    last(transport.lists).response.reply(ok({ conversations: [listed(bob, 1)], next: null }));
    await openBobWithDraft();
    const before = home().chat.getState();
    expect(home().disconnected).toBe(false);

    last(transport.streams).disconnect();
    expect(home().disconnected).toBe(true);
    expect(home().chat.getState()).toEqual(before);

    await vi.advanceTimersByTimeAsync(1_000);
    last(transport.streams).opened.reply(ok(null));
    await settle();
    last(transport.streams).deliver(delivery(message(3)));
    last(transport.lists).response.reply(ok({ conversations: [listed(carol, 3), listed(bob, 2)], next: null }));
    last(transport.histories).response.reply(ok({ messages: [message(1), message(2)], hasMore: false }));
    await settle();
    expect(home().disconnected).toBe(true);
    expect(home().chat.getState()).toEqual(before);

    last(transport.currentUsers).response.reply(ok(alice));
    await settle();
    expect(home().disconnected).toBe(false);
    const { list, conversation } = home().chat.getState();
    expect(list.conversations.map(({ partner }) => partner.handle)).toEqual(['bob', 'carol']);
    expect(conversation?.messages.map(({ position }) => position)).toEqual([1, 2, 3]);
    expect(conversation?.draft).toBe('入力中の本文');
  });

  it('示している間も、送信は、要求を送り、完了すれば示す。到達できなければ、本文を保ち、復帰の後にも、送り直さない(RCN-07)', async () => {
    await openAsAlice();
    await openBobWithDraft();
    const { chat } = home();
    last(transport.streams).disconnect();

    chat.send();
    expect(transport.sends).toHaveLength(1);
    const sent = message(2, { senderId: alice.id, body: '入力中の本文' });
    last(transport.sends).response.reply(ok(sent));
    await settle();
    expect(chat.getState().conversation?.messages.map(({ position }) => position)).toEqual([1, 2]);

    chat.setDraft('次の本文');
    chat.send();
    last(transport.sends).response.reply({ kind: 'unreachable' });
    await settle();
    const failed = chat.getState().conversation;
    expect(failed).toMatchObject({ draft: '次の本文', sendNotice: 'incomplete' });

    await vi.advanceTimersByTimeAsync(1_000);
    last(transport.streams).opened.reply(ok(null));
    await settle();
    last(transport.lists).response.reply(ok({ conversations: [listed(bob, 2)], next: null }));
    last(transport.histories).response.reply(ok({ messages: [message(1), sent], hasMore: false }));
    await settle();
    last(transport.currentUsers).response.reply(ok(alice));
    await vi.advanceTimersByTimeAsync(20_000);
    expect(home().disconnected).toBe(false);
    expect(transport.sends).toHaveLength(2);
    // 変わるのは、取得した一覧で得た、相手のプレゼンスだけである(PRES-05)。
    expect(chat.getState().conversation).toEqual({ ...failed, presence: 'offline' });
  });

  it('要求が完了しないことでは、示さない(RCN-01)', async () => {
    await openAsAlice();
    last(transport.lists).response.reply({ kind: 'unreachable' });
    await openBobWithDraft();
    home().chat.send();
    last(transport.sends).response.reply({ kind: 'unreachable' });
    await settle();
    expect(home().disconnected).toBe(false);
    expect(transport.streams).toHaveLength(1);
  });

  it.each(['一覧', '履歴'])('復帰の取得(%s)が、AUTH-03 で拒否された場合は、ログインを求め、試みをやめる(RCN-05)', async (which) => {
    await openAsAlice();
    await openBobWithDraft();
    const { chat } = home();
    await loseAndReconnect();
    const { response } = which === '一覧' ? last(transport.lists) : last(transport.histories);
    response.reply(rejected('login_required'));
    await settle();
    expect(signIn().reason).toBe('loginRequired');
    expect(chat.getState().conversation).toBeNull();
    expect(last(transport.streams).closed).toBe(true);

    await vi.advanceTimersByTimeAsync(120_000);
    expect(transport.streams).toHaveLength(2);
    // 1回は、アプリを開いた時のものである。
    expect(transport.currentUsers).toHaveLength(1);
  });

  it('接続が成り立たず、ログイン状態が無効であれば、ログインを求め、試みをやめる(RCN-05)', async () => {
    await openAsAlice();
    last(transport.streams).disconnect();
    await vi.advanceTimersByTimeAsync(1_000);
    last(transport.streams).opened.reply({ kind: 'unreachable' });
    await settle();
    last(transport.currentUsers).response.reply(rejected('login_required'));
    await settle();
    expect(signIn().reason).toBe('loginRequired');
    await vi.advanceTimersByTimeAsync(120_000);
    expect(transport.streams).toHaveLength(2);
  });

  it('別の利用者のログイン状態であれば、ログインを求め、取得の結果と、配信を、示さない(RCN-06)', async () => {
    await openAsAlice();
    await openBobWithDraft();
    const { chat } = home();
    const seen: string[] = [];
    chat.subscribe((state) => seen.push(JSON.stringify(state)));
    await loseAndReconnect();
    last(transport.streams).deliver(delivery(message(7, { conversationId: 'conv-bob-carol' }), [bob.id, carol.id]));
    last(transport.lists).response.reply(ok({ conversations: [listed(carol, 5)], next: null }));
    last(transport.histories).response.reply(rejected('not_found'));
    await settle();
    last(transport.currentUsers).response.reply(ok(carol));
    await settle();
    expect(signIn().reason).toBe('loginRequired');
    expect(seen).toEqual([]);
    expect(chat.getState().list.conversations).toEqual([]);
    expect(last(transport.streams).closed).toBe(true);
  });

  it.each([
    ['次の試みを待つ間', 0],
    ['試みの間', 1_000],
  ])('%s に、画面を離れると、試みをやめる', async (_label, wait) => {
    await openAsAlice();
    last(transport.streams).disconnect();
    await vi.advanceTimersByTimeAsync(wait);
    const before = transport.streams.length;
    app.openConfirmation('token-1');
    expect(last(transport.streams).closed).toBe(true);
    await vi.advanceTimersByTimeAsync(120_000);
    expect(transport.streams).toHaveLength(before);
    expect(app.getScreen().kind).toBe('register');
  });

  it('ログアウトの応答を待つ間に、試みで、ログイン状態が無効と分かっても、ログインが必要であることを、示さない(AUTH-25)', async () => {
    await openAsAlice();
    last(transport.streams).disconnect();
    await vi.advanceTimersByTimeAsync(1_000);
    app.logout();
    last(transport.streams).opened.reply({ kind: 'unreachable' });
    await settle();
    last(transport.currentUsers).response.reply(rejected('login_required'));
    await settle();
    expect(home().loggingOut).toBe(true);
    last(transport.logouts).response.reply(ok(null));
    await settle();
    expect(signIn().reason).toBeNull();
  });
});

describe('ログアウト(AUTH-25)', () => {
  it.each([
    ['成功', ok(null)],
    ['ログイン状態が、既に無効である', rejected('login_required')],
  ])('%s の場合は、情報を捨てて、ログインの画面を、理由を添えずに示す', async (_label, result) => {
    await openAsAlice();
    await openBobWithDraft();
    const { chat } = home();
    app.logout();
    app.logout();
    expect(transport.logouts).toHaveLength(1);
    expect(home().loggingOut).toBe(true);

    last(transport.logouts).response.reply(result);
    await settle();
    expect(signIn().reason).toBeNull();
    expect(last(transport.streams).closed).toBe(true);
    expect(chat.getState().conversation).toBeNull();
  });

  it('応答より先に、終わりが伝わっても、ログインが必要であることを、示さない', async () => {
    await openAsAlice();
    const { chat } = home();
    chat.find();
    app.logout();
    last(transport.streams).endSession();
    last(transport.finds).response.reply(rejected('login_required'));
    await settle();
    expect(home().loggingOut).toBe(true);

    last(transport.logouts).response.reply(ok(null));
    await settle();
    expect(signIn().reason).toBeNull();
  });

  it.each([
    ['失敗', { kind: 'failed' } as const],
    ['到達できない', { kind: 'unreachable' } as const],
  ])('完了しなかった場合(%s)は、ログイン済みの画面のまま、そのことを示し、やり直せる', async (_label, result) => {
    await openAsAlice();
    app.logout();
    last(transport.logouts).response.reply(result);
    await settle();
    expect(home()).toMatchObject({ me: alice, loggingOut: false, notice: 'incomplete' });
    expect(last(transport.streams).closed).toBe(false);

    app.logout();
    expect(home()).toMatchObject({ loggingOut: true, notice: null });
    expect(transport.logouts).toHaveLength(2);
  });

  it('応答が届かなくても、終わりが伝わっていれば、前の利用者の情報を、示し続けない(AUTH-26)', async () => {
    await openAsAlice();
    app.logout();
    last(transport.streams).endSession();
    await vi.advanceTimersByTimeAsync(10_000);
    expect(signIn().reason).toBeNull();
  });
});

describe('画面の知らせ', () => {
  it('画面が変わるたびに、知らせる。やめた後は、知らせない', async () => {
    const seen: string[] = [];
    const unsubscribe = app.subscribe((screen) => seen.push(screen.kind));
    await openAsAlice();
    expect(seen).toEqual(['checking', 'checking', 'home']);

    unsubscribe();
    app.logout();
    expect(seen).toHaveLength(3);
  });
});
