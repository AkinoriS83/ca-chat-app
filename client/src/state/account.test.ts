import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { createAccount, type Account } from './account';
import type { Language } from './language';
import { alice, FakeTransport, last, ok, rejected, settle } from './testing';
import type { Profile } from './types';

// ログイン済みの画面の部分を扱う、状態と手順のテスト。通信を、偽の実装に替え、時計を進める(ADR-0006「テストの割り当て」)。

let transport: FakeTransport;
let account: Account;
let onLoginRequired: ReturnType<typeof vi.fn<() => void>>;
let onProfileChanged: ReturnType<typeof vi.fn<(me: Profile) => void>>;
// language は、その時点の表示言語。
let language: Language;

beforeEach(() => {
  vi.useFakeTimers();
  transport = new FakeTransport();
  onLoginRequired = vi.fn<() => void>();
  onProfileChanged = vi.fn<(me: Profile) => void>();
  language = 'ja';
  account = createAccount({ transport, language: () => language, me: alice, onLoginRequired, onProfileChanged });
});

afterEach(() => {
  vi.useRealTimers();
});

describe('秘密の変更(AUTH-36)', () => {
  const empty = { current: '', next: '', busy: false, changed: false, notice: null };
  const form = () => account.getState().secretChange;

  it('変更すると、入力を空にし、変更したことを、次の入力まで示す', async () => {
    expect(form()).toEqual(empty);
    account.setSecretChange({ current: ' old ' });
    account.setSecretChange({ next: ' new ' });
    account.changeSecret();
    account.changeSecret();
    account.setSecretChange({ next: 'other' });
    expect(transport.changes).toHaveLength(1);
    expect(last(transport.changes)).toMatchObject({ current: ' old ', next: ' new ' });
    expect(form()).toMatchObject({ next: ' new ', busy: true });

    last(transport.changes).response.reply(ok(null));
    await settle();
    expect(form()).toEqual({ ...empty, changed: true });

    account.setSecretChange({ current: 'a' });
    expect(form()).toEqual({ ...empty, current: 'a' });
  });

  it.each([
    [rejected('invalid_input'), 'changeRejected'],
    [rejected('secret_too_short'), 'secretTooShort'],
    [rejected('secret_too_long'), 'secretTooLong'],
    [rejected('secret_unchanged'), 'secretUnchanged'],
    [rejected('change_blocked'), 'tryLater'],
    [rejected('current_secret_wrong'), 'currentSecretWrong'],
    [{ kind: 'failed' } as const, 'incomplete'],
    [{ kind: 'unreachable' } as const, 'incomplete'],
  ])('完了しなかった場合は、理由を示し、2つの入力を、空にする(%#)', async (result, notice) => {
    account.setSecretChange({ current: 'old', next: 'new' });
    account.changeSecret();
    last(transport.changes).response.reply(result);
    await settle();
    expect(form()).toEqual({ ...empty, notice });
    expect(onLoginRequired).not.toHaveBeenCalled();

    account.changeSecret();
    expect(form()).toMatchObject({ busy: true, notice: null });
  });
});

describe('プロフィールの編集(AUTH-43、AUTH-44)', () => {
  const form = () => account.getState().profile;
  const initial = {
    handle: 'alice',
    displayName: 'Alice',
    edited: false,
    busy: false,
    changed: false,
    notice: null,
    errors: {},
  };

  it('入力の、初めの値は、現在の値である。書き換えられていない間は、送らない', () => {
    expect(form()).toEqual(initial);
    account.editProfile();
    account.setProfile({ handle: 'alice2' });
    expect(form().edited).toBe(true);
    account.setProfile({ handle: 'alice' });
    expect(form().edited).toBe(false);
    account.editProfile();
    expect(transport.edits).toHaveLength(0);
  });

  it('書き換えられた項目だけを送り、変更後の値を、入力に入れ、変更したことを、次の入力まで示す', async () => {
    // 送る前に、検証も、書き換えもしない。
    account.setProfile({ handle: ' Alice2' });
    account.editProfile();
    account.editProfile();
    account.setProfile({ handle: 'other' });
    expect(transport.edits).toHaveLength(1);
    expect(last(transport.edits).patch).toStrictEqual({ handle: ' Alice2' });
    expect(form()).toMatchObject({ handle: ' Alice2', busy: true });
    expect(onProfileChanged).not.toHaveBeenCalled();

    const changed = { ...alice, handle: 'alice2' };
    last(transport.edits).response.reply(ok(changed));
    await settle();
    expect(form()).toEqual({ ...initial, handle: 'alice2', changed: true });
    expect(onProfileChanged).toHaveBeenCalledExactlyOnceWith(changed);

    // 次は、変更後の値と比べる。
    account.setProfile({ displayName: '新しい名前' });
    expect(form()).toMatchObject({ edited: true, changed: false });
    account.editProfile();
    expect(last(transport.edits).patch).toStrictEqual({ displayName: '新しい名前' });
    last(transport.edits).response.reply({ kind: 'failed' });
    await settle();
    account.setProfile({ handle: 'alice' });
    account.editProfile();
    expect(last(transport.edits).patch).toStrictEqual({ handle: 'alice', displayName: '新しい名前' });
  });

  it('正しくない項目を、理由とともに示し、入力を保つ(AUTH-47)', async () => {
    account.setProfile({ handle: 'Ab', displayName: '' });
    account.editProfile();
    const fields = { handle: 'too_short', displayName: 'empty' } as const;
    last(transport.edits).response.reply({ kind: 'rejected', code: 'profile_invalid', fields });
    await settle();
    expect(form()).toEqual({ ...initial, handle: 'Ab', displayName: '', edited: true, errors: fields });
    account.editProfile();
    expect(form().errors).toEqual({});
  });

  it.each([
    [rejected('invalid_input'), 'profileRejected'],
    [rejected('handle_taken'), 'handleTaken'],
    [rejected('rate_limited'), 'tryLater'],
    // 項目ごとの理由を、読めなかった場合。
    [rejected('profile_invalid'), 'incomplete'],
    [{ kind: 'failed' } as const, 'incomplete'],
    [{ kind: 'unreachable' } as const, 'incomplete'],
  ])('完了しなかった場合は、理由を示し、入力を保つ(%#)', async (result, notice) => {
    account.setProfile({ handle: 'alice2' });
    account.editProfile();
    last(transport.edits).response.reply(result);
    await settle();
    expect(form()).toEqual({ ...initial, handle: 'alice2', edited: true, notice });
    expect(onProfileChanged).not.toHaveBeenCalled();

    account.editProfile();
    expect(form()).toMatchObject({ busy: true, notice: null });
  });
});

describe('連絡先の変更の申し込み(AUTH-49)', () => {
  const empty = { current: '', contact: '', busy: false, accepted: false, notice: null };
  const form = () => account.getState().contactChange;

  it('申し込むと、入力を空にし、案内を送ったことを、次の入力まで示す。その時点の表示言語を添える(LNG-07)', async () => {
    expect(form()).toEqual(empty);
    account.setContactChange({ current: ' secret ' });
    account.setContactChange({ contact: ' New@example.com' });
    language = 'en';
    account.applyContactChange();
    account.applyContactChange();
    account.setContactChange({ contact: 'other' });
    expect(transport.contactChanges).toHaveLength(1);
    expect(last(transport.contactChanges)).toMatchObject({
      current: ' secret ',
      contact: ' New@example.com',
      language: 'en',
    });
    expect(form()).toMatchObject({ contact: ' New@example.com', busy: true });

    last(transport.contactChanges).response.reply(ok(null));
    await settle();
    expect(form()).toEqual({ ...empty, accepted: true });
    account.setContactChange({ contact: 'a' });
    expect(form()).toEqual({ ...empty, contact: 'a' });
  });

  it.each([
    [rejected('invalid_input'), 'contactChangeRejected'],
    [rejected('contact_invalid'), 'contactInvalid'],
    [rejected('change_blocked'), 'tryLater'],
    [rejected('current_secret_wrong'), 'currentSecretWrong'],
    [rejected('rate_limited'), 'tryLater'],
    [{ kind: 'failed' } as const, 'incomplete'],
    [{ kind: 'unreachable' } as const, 'incomplete'],
  ])('完了しなかった場合は、理由を示し、新しい連絡先を保ち、現在の秘密を、空にする(%#)', async (result, notice) => {
    account.setContactChange({ current: 'secret', contact: 'new@example.com' });
    account.applyContactChange();
    last(transport.contactChanges).response.reply(result);
    await settle();
    expect(form()).toEqual({ ...empty, contact: 'new@example.com', notice });

    account.applyContactChange();
    expect(form()).toMatchObject({ busy: true, notice: null });
  });
});

describe('ログイン状態と、画面の終わり(AUTH-26)', () => {
  it('どの要求でも、ログイン状態が無効であれば、ログインが要ることを知らせる', async () => {
    account.changeSecret();
    last(transport.changes).response.reply(rejected('login_required'));
    account.setProfile({ handle: 'alice2' });
    account.editProfile();
    last(transport.edits).response.reply(rejected('login_required'));
    account.applyContactChange();
    last(transport.contactChanges).response.reply(rejected('login_required'));
    await settle();
    expect(onLoginRequired).toHaveBeenCalledTimes(3);
  });

  it.each([ok(null), rejected('login_required')])('閉じた後は、情報と、待っていた結果を捨て、何も知らせない(%#)', async (result) => {
    const listener = vi.fn();
    account.subscribe(listener);
    const input = (): void => {
      account.setSecretChange({ current: 'old' });
      account.changeSecret();
      account.setProfile({ handle: 'alice2' });
      account.editProfile();
      account.setContactChange({ contact: 'new@example.com' });
      account.applyContactChange();
    };
    input();
    listener.mockClear();
    account.close();
    last(transport.changes).response.reply(result);
    last(transport.edits).response.reply(result.kind === 'ok' ? ok(alice) : result);
    last(transport.contactChanges).response.reply(result);
    await settle();
    input();
    const { secretChange, profile, contactChange } = account.getState();
    expect(secretChange).toMatchObject({ current: '', busy: false, changed: false });
    expect(profile).toMatchObject({ handle: '', displayName: '', busy: false, changed: false });
    expect(contactChange).toMatchObject({ contact: '', busy: false, accepted: false });
    expect([transport.changes, transport.edits, transport.contactChanges].map((sent) => sent.length)).toEqual([1, 1, 1]);
    expect(listener).not.toHaveBeenCalled();
    expect(onLoginRequired).not.toHaveBeenCalled();
    expect(onProfileChanged).not.toHaveBeenCalled();
  });
});
