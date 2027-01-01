// ログインしている利用者の、プロフィールと、認証に用いる情報を扱う、状態と手順(ADR-0002)。Svelte と、ブラウザの通信の
// 機能に依らない。
//
// ログイン済みの画面の、3つの部分(秘密の変更 AUTH-36、プロフィールの編集 AUTH-43、連絡先の変更の申し込み AUTH-49)を担う。
// 1回のログインに、1つ作り、ログイン済みの画面を離れると、捨てる。画面の種類を、知らない。画面を替えるのは、app.ts である。

import type { Language } from './language';
import { isLoginRequired, noticeFor, withTimeout, type Notice, type Outcome } from './request';
import type { Profile, ProfileErrors, ProfilePatch, Result, Transport } from './types';

// SecretChangeForm は、秘密の変更の部分(AUTH-36)。changed は、変更したことを示す。次の入力まで、true である。
export interface SecretChangeForm {
  current: string;
  next: string;
  busy: boolean;
  changed: boolean;
  notice: Notice | null;
}

// ProfileForm は、プロフィールの編集の部分(AUTH-43)。入力の、初めの値は、現在の値である。
export interface ProfileForm {
  handle: string;
  displayName: string;
  // edited は、入力のどちらかが、現在の値と異なることを示す。false の間は、送信を受け付けない。
  edited: boolean;
  busy: boolean;
  // changed は、変更したことを示す。次の入力まで、true である。
  changed: boolean;
  notice: Notice | null;
  // errors は、正しくない項目と、その理由(AUTH-47)。
  errors: ProfileErrors;
}

// ContactChangeForm は、連絡先の変更の申し込みの部分(AUTH-49)。accepted は、案内を送ったことを示す。次の入力まで、true である。
export interface ContactChangeForm {
  // current は、現在の秘密、contact は、新しい連絡先。
  current: string;
  contact: string;
  busy: boolean;
  accepted: boolean;
  notice: Notice | null;
}

// AccountState は、画面が示すもの。変わるたびに、新しい値になる。
export interface AccountState {
  secretChange: SecretChangeForm;
  profile: ProfileForm;
  contactChange: ContactChangeForm;
}

export interface Account {
  getState(): AccountState;
  // 状態が変わるたびに、listener を呼ぶ。戻り値は、やめるための関数である。
  subscribe(listener: (state: AccountState) => void): () => void;
  setSecretChange(patch: Partial<Pick<SecretChangeForm, 'current' | 'next'>>): void;
  changeSecret(): void;
  setProfile(patch: ProfilePatch): void;
  editProfile(): void;
  setContactChange(patch: Partial<Pick<ContactChangeForm, 'current' | 'contact'>>): void;
  applyContactChange(): void;
  // 持っている情報と、応答を待っている要求の結果を、捨てる(AUTH-26)。以後、使わない。
  close(): void;
}

export interface AccountDeps {
  transport: Transport;
  // language は、その時点の表示言語を返す(LNG-07)。
  language: () => Language;
  // me は、ログインしている利用者。
  me: Profile;
  // onLoginRequired は、要求が、ログイン状態を確かめられないことによって、拒否された時に、呼ぶ(AUTH-03)。
  onLoginRequired: () => void;
  // onProfileChanged は、編集が成功した時に、変更後のプロフィールを渡して、呼ぶ(AUTH-44)。
  onProfileChanged: (me: Profile) => void;
}

const emptySecretChange: SecretChangeForm = { current: '', next: '', busy: false, changed: false, notice: null };
const emptyContactChange: ContactChangeForm = { current: '', contact: '', busy: false, accepted: false, notice: null };

// profileForm は、プロフィールを、入力の値とする、編集の部分を作る。
function profileForm({ handle, displayName }: Pick<Profile, 'handle' | 'displayName'>): ProfileForm {
  return { handle, displayName, edited: false, busy: false, changed: false, notice: null, errors: {} };
}

export function createAccount(deps: AccountDeps): Account {
  const { transport, language, onLoginRequired, onProfileChanged } = deps;
  let state: AccountState = {
    secretChange: emptySecretChange,
    profile: profileForm(deps.me),
    contactChange: emptyContactChange,
  };
  // current は、ログインしている利用者の、現在のプロフィール。編集の入力と比べる。
  let current = deps.me;
  const listeners = new Set<(state: AccountState) => void>();
  let closed = false;

  function update(patch: Partial<AccountState>): void {
    state = { ...state, ...patch };
    for (const listener of listeners) listener(state);
  }

  // ask は、要求の結果を、handle に渡す。捨てた後の結果と、AUTH-03 の拒否は、渡さない。
  function ask<T>(request: Promise<Result<T>>, handle: (outcome: Outcome<T>) => void): void {
    void withTimeout(request).then((outcome) => {
      if (closed) return;
      if (isLoginRequired(outcome)) {
        onLoginRequired();
        return;
      }
      handle(outcome);
    });
  }

  function updateSecretChange(patch: Partial<SecretChangeForm>): void {
    update({ secretChange: { ...state.secretChange, ...patch } });
  }

  function setSecretChange(patch: Partial<Pick<SecretChangeForm, 'current' | 'next'>>): void {
    if (!closed && !state.secretChange.busy) updateSecretChange({ ...patch, changed: false });
  }

  function changeSecret(): void {
    if (closed || state.secretChange.busy) return;
    const { current: currentSecret, next } = state.secretChange;
    updateSecretChange({ busy: true, changed: false, notice: null });
    ask(transport.changeSecret(currentSecret, next), (outcome) => {
      // 完了したかどうかに依らず、2つの入力を、空にする。
      const done = { current: '', next: '', busy: false };
      if (outcome.kind === 'ok') updateSecretChange({ ...done, changed: true });
      else updateSecretChange({ ...done, notice: noticeFor('changeSecret', outcome) });
    });
  }

  // editedItems は、入力のうち、現在の値と異なる項目を返す。
  function editedItems({ handle, displayName }: ProfileForm): ProfilePatch {
    const patch: ProfilePatch = {};
    if (handle !== current.handle) patch.handle = handle;
    if (displayName !== current.displayName) patch.displayName = displayName;
    return patch;
  }

  function updateProfile(patch: Partial<ProfileForm>): void {
    update({ profile: { ...state.profile, ...patch } });
  }

  function setProfile(patch: ProfilePatch): void {
    if (closed || state.profile.busy) return;
    const next = { ...state.profile, ...patch, changed: false };
    updateProfile({ ...next, edited: Object.keys(editedItems(next)).length > 0 });
  }

  function editProfile(): void {
    if (closed || state.profile.busy || !state.profile.edited) return;
    // 書き換えられた項目だけを送る。送る前に検証しない。正は、サーバーである。
    const patch = editedItems(state.profile);
    updateProfile({ busy: true, changed: false, notice: null, errors: {} });
    ask(transport.editProfile(patch), (outcome) => {
      if (outcome.kind === 'ok') {
        current = outcome.value;
        update({ profile: { ...profileForm(current), changed: true } });
        onProfileChanged(current);
        return;
      }
      // 入力された値を、保つ。
      const errors = outcome.kind === 'rejected' ? (outcome.fields ?? {}) : {};
      if (Object.keys(errors).length > 0) updateProfile({ busy: false, errors });
      else updateProfile({ busy: false, notice: noticeFor('editProfile', outcome) });
    });
  }

  function updateContactChange(patch: Partial<ContactChangeForm>): void {
    update({ contactChange: { ...state.contactChange, ...patch } });
  }

  function setContactChange(patch: Partial<Pick<ContactChangeForm, 'current' | 'contact'>>): void {
    if (!closed && !state.contactChange.busy) updateContactChange({ ...patch, accepted: false });
  }

  // applyContactChange は、その時点の表示言語を添えて、申し込む(LNG-07)。
  function applyContactChange(): void {
    if (closed || state.contactChange.busy) return;
    const { current: currentSecret, contact } = state.contactChange;
    updateContactChange({ busy: true, accepted: false, notice: null });
    ask(transport.applyContactChange(currentSecret, contact, language()), (outcome) => {
      if (outcome.kind === 'ok') update({ contactChange: { ...emptyContactChange, accepted: true } });
      // 新しい連絡先を保ち、現在の秘密の入力を、空にする。
      else updateContactChange({ current: '', busy: false, notice: noticeFor('applyContactChange', outcome) });
    });
  }

  function close(): void {
    closed = true;
    listeners.clear();
    current = { id: '', handle: '', displayName: '' };
    state = { secretChange: emptySecretChange, profile: profileForm(current), contactChange: emptyContactChange };
  }

  return {
    getState: () => state,
    subscribe(listener) {
      listeners.add(listener);
      return () => {
        listeners.delete(listener);
      };
    },
    setSecretChange,
    changeSecret,
    setProfile,
    editProfile,
    setContactChange,
    applyContactChange,
    close,
  };
}
