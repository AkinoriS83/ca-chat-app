<script lang="ts">
  // プロフィールの編集(AUTH-43)。書き換えられていない間は、送信を受け付けない。
  import type { Account, ProfileEdit } from '../../state/account';
  import type { FieldReason } from '../../state/types';
  import Field from '../Field.svelte';
  import type { Texts } from '../texts/texts';

  let { account, edit, t }: { account: Account; edit: ProfileEdit; t: Texts } = $props();

  function reasonText(reason: FieldReason | undefined): string | undefined {
    return reason === undefined ? undefined : t.fieldReasons[reason];
  }

  function submit(event: SubmitEvent): void {
    event.preventDefault();
    account.editProfile();
  }
</script>

<section class="stack" aria-labelledby="profile">
  <h2 id="profile">{t.profileHeading}</h2>
  <form class="fields" onsubmit={submit}>
    <Field
      label={t.newHandle}
      kind="handle"
      autocomplete="off"
      rule={t.rules.handle}
      error={reasonText(edit.errors.handle)}
      value={edit.handle}
      readonly={edit.busy}
      oninput={(handle) => account.setProfile({ handle })}
    />
    <Field
      label={t.newDisplayName}
      autocomplete="off"
      rule={t.rules.displayName}
      error={reasonText(edit.errors.displayName)}
      value={edit.displayName}
      readonly={edit.busy}
      oninput={(displayName) => account.setProfile({ displayName })}
    />
    <button type="submit" disabled={edit.busy || !edit.edited}>{t.editProfile}</button>
    {#if edit.changed}
      <p role="status">{t.profileChanged}</p>
    {/if}
    {#if edit.notice !== null}
      <p class="notice" role="alert">{t.notices[edit.notice]}</p>
    {/if}
  </form>
</section>
