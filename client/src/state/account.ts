// ログインしている利用者の、プロフィールと、認証に用いる情報を扱う、状態と手順(ADR-0002)。Svelte と、ブラウザの通信の
// 機能に依らない。
//
// ログイン済みの画面の、3つの編集(プロフィール AUTH-43、秘密の変更 AUTH-36、連絡先の変更の申し込み AUTH-49)を担う。状態は、
// 選んでいる編集、1つだけを持つ。示していない編集の、入力された秘密を、保たないためである。
// 1回のログインに、1つ作り、ログイン済みの画面を離れると、捨てる。画面の種類を、知らない。画面を替えるのは、app.ts である。

import type { Language } from './language';
import { createRequests, noticeFor, type Notice } from './request';
import { createStore } from './store';
import type { Profile, ProfileErrors, ProfilePatch, Transport } from './types';

// ProfileEdit は、プロフィールの編集(AUTH-43)。入力の、初めの値は、選んだ時点の、現在の値である。
export interface ProfileEdit {
  kind: 'profile';
  handle: string;
  displayName: string;
  // edited は、入力のどちらかが、現在の値と異なることを示す。false の間は、送信を受け付けない。
  edited: boolean;
  // busy は、応答を待つ間、true である(ほかの編集も、同じ)。その間は、閉じることも、切り替えることも、できない。
  busy: boolean;
  // changed は、変更したことを示す。次の入力まで、true である。
  changed: boolean;
  notice: Notice | null;
  // errors は、正しくない項目と、その理由(AUTH-47)。
  errors: ProfileErrors;
}

// SecretEdit は、秘密の変更(AUTH-36)。changed は、変更したことを示す。次の入力まで、true である。
export interface SecretEdit {
  kind: 'secret';
  current: string;
  next: string;
  busy: boolean;
  changed: boolean;
  notice: Notice | null;
}

// ContactEdit は、連絡先の変更の申し込み(AUTH-49)。accepted は、案内を送ったことを示す。次の入力まで、true である。
export interface ContactEdit {
  kind: 'contact';
  // current は、現在の秘密、contact は、新しい連絡先。
  current: string;
  contact: string;
  busy: boolean;
  accepted: boolean;
  notice: Notice | null;
}

export type Edit = ProfileEdit | SecretEdit | ContactEdit;
export type EditKind = Edit['kind'];

// AccountState は、画面が示すもの。変わるたびに、新しい値になる。
export interface AccountState {
  // edit は、選んでいる編集。選んでいない間は、null である。
  edit: Edit | null;
}

export interface Account {
  getState(): AccountState;
  // 状態が変わるたびに、listener を呼ぶ。戻り値は、やめるための関数である。
  subscribe(listener: (state: AccountState) => void): () => void;
  // 編集を選ぶ。選んでいた、ほかの編集の、入力と、結果の表示を、捨てる。応答を待つ間は、替えない。
  openEdit(kind: EditKind): void;
  // 編集を閉じて、入力と、結果の表示を、捨てる。応答を待つ間は、閉じない。
  closeEdit(): void;
  // 次の操作は、その編集を選んでいる間だけ、働く。
  setSecretChange(patch: Partial<Pick<SecretEdit, 'current' | 'next'>>): void;
  changeSecret(): void;
  setProfile(patch: ProfilePatch): void;
  editProfile(): void;
  setContactChange(patch: Partial<Pick<ContactEdit, 'current' | 'contact'>>): void;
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

// profileEdit は、プロフィールを、入力の値とする、編集を作る。
function profileEdit({ handle, displayName }: Profile): ProfileEdit {
  return { kind: 'profile', handle, displayName, edited: false, busy: false, changed: false, notice: null, errors: {} };
}

const emptySecretEdit: SecretEdit = { kind: 'secret', current: '', next: '', busy: false, changed: false, notice: null };
const emptyContactEdit: ContactEdit = {
  kind: 'contact',
  current: '',
  contact: '',
  busy: false,
  accepted: false,
  notice: null,
};

export function createAccount(deps: AccountDeps): Account {
  const { transport, language, onLoginRequired, onProfileChanged } = deps;
  const requests = createRequests(onLoginRequired);
  const store = createStore<AccountState>({ edit: null });
  // current は、ログインしている利用者の、現在のプロフィール。編集の入力と比べる。null は、捨てた後である。
  let current: Profile | null = deps.me;

  function show(edit: Edit | null): void {
    store.set({ edit });
  }

  // idle は、選んでいる編集が、kind であり、応答を待っていない場合に、それを返す。
  function idle<K extends EditKind>(kind: K): Extract<Edit, { kind: K }> | null {
    const { edit } = store.get();
    return edit !== null && edit.kind === kind && !edit.busy ? (edit as Extract<Edit, { kind: K }>) : null;
  }

  function openEdit(kind: EditKind): void {
    const { edit } = store.get();
    if (current === null || edit?.busy === true || edit?.kind === kind) return;
    if (kind === 'profile') show(profileEdit(current));
    else show(kind === 'secret' ? emptySecretEdit : emptyContactEdit);
  }

  function closeEdit(): void {
    const { edit } = store.get();
    if (edit !== null && !edit.busy) show(null);
  }

  // 応答を待つ間は、編集が替わらず、入力も変わらない。このため、応答の後の状態は、送った時の編集から作る。

  function setSecretChange(patch: Partial<Pick<SecretEdit, 'current' | 'next'>>): void {
    const edit = idle('secret');
    if (edit !== null) show({ ...edit, ...patch, changed: false });
  }

  function changeSecret(): void {
    const edit = idle('secret');
    if (edit === null) return;
    show({ ...edit, busy: true, changed: false, notice: null });
    requests.ask(transport.changeSecret(edit.current, edit.next), (outcome) => {
      // 完了したかどうかに依らず、2つの入力を、空にする。
      if (outcome.kind === 'ok') show({ ...emptySecretEdit, changed: true });
      else show({ ...emptySecretEdit, notice: noticeFor('changeSecret', outcome) });
    });
  }

  // editedItems は、入力のうち、現在の値と異なる項目を返す。
  function editedItems({ handle, displayName }: ProfileEdit): ProfilePatch {
    const patch: ProfilePatch = {};
    if (handle !== current?.handle) patch.handle = handle;
    if (displayName !== current?.displayName) patch.displayName = displayName;
    return patch;
  }

  function setProfile(patch: ProfilePatch): void {
    const edit = idle('profile');
    if (edit === null) return;
    const next = { ...edit, ...patch, changed: false };
    show({ ...next, edited: Object.keys(editedItems(next)).length > 0 });
  }

  function editProfile(): void {
    const edit = idle('profile');
    if (edit === null || !edit.edited) return;
    const sent: ProfileEdit = { ...edit, changed: false, notice: null, errors: {} };
    show({ ...sent, busy: true });
    // 書き換えられた項目だけを送る。送る前に検証しない。正は、サーバーである。
    requests.ask(transport.editProfile(editedItems(edit)), (outcome) => {
      if (outcome.kind === 'ok') {
        current = outcome.value;
        show({ ...profileEdit(current), changed: true });
        onProfileChanged(current);
        return;
      }
      // 入力された値を、保つ。
      const errors = outcome.kind === 'rejected' ? (outcome.fields ?? {}) : {};
      if (Object.keys(errors).length > 0) show({ ...sent, errors });
      else show({ ...sent, notice: noticeFor('editProfile', outcome) });
    });
  }

  function setContactChange(patch: Partial<Pick<ContactEdit, 'current' | 'contact'>>): void {
    const edit = idle('contact');
    if (edit !== null) show({ ...edit, ...patch, accepted: false });
  }

  // applyContactChange は、その時点の表示言語を添えて、申し込む(LNG-07)。
  function applyContactChange(): void {
    const edit = idle('contact');
    if (edit === null) return;
    show({ ...edit, busy: true, accepted: false, notice: null });
    requests.ask(transport.applyContactChange(edit.current, edit.contact, language()), (outcome) => {
      if (outcome.kind === 'ok') show({ ...emptyContactEdit, accepted: true });
      // 新しい連絡先を保ち、現在の秘密の入力を、空にする。
      else show({ ...emptyContactEdit, contact: edit.contact, notice: noticeFor('applyContactChange', outcome) });
    });
  }

  return {
    getState: store.get,
    subscribe: store.subscribe,
    openEdit,
    closeEdit,
    setSecretChange,
    changeSecret,
    setProfile,
    editProfile,
    setContactChange,
    applyContactChange,
    close() {
      requests.close();
      current = null;
      store.close({ edit: null });
    },
  };
}
