<script lang="ts">
  // プロフィールの編集(AUTH-43)。書き換えられていない間は、送信を受け付けない。
  import type { Account, ProfileForm } from '../../state/account';
  import type { FieldReason } from '../../state/types';
  import Field from '../Field.svelte';
  import type { Texts } from '../texts/texts';

  let { account, form, t }: { account: Account; form: ProfileForm; t: Texts } = $props();

  function reasonText(reason: FieldReason | undefined): string | undefined {
    return reason === undefined ? undefined : t.fieldReasons[reason];
  }

  function submit(event: SubmitEvent): void {
    event.preventDefault();
    account.editProfile();
  }
</script>

<section aria-labelledby="profile">
  <h2 id="profile">{t.profileHeading}</h2>
  <form class="fields" onsubmit={submit}>
    <Field
      label={t.newHandle}
      kind="handle"
      autocomplete="off"
      rule={t.rules.handle}
      error={reasonText(form.errors.handle)}
      value={form.handle}
      readonly={form.busy}
      oninput={(handle) => account.setProfile({ handle })}
    />
    <Field
      label={t.newDisplayName}
      autocomplete="off"
      rule={t.rules.displayName}
      error={reasonText(form.errors.displayName)}
      value={form.displayName}
      readonly={form.busy}
      oninput={(displayName) => account.setProfile({ displayName })}
    />
    <button type="submit" disabled={form.busy || !form.edited}>{t.editProfile}</button>
    {#if form.changed}
      <p role="status">{t.profileChanged}</p>
    {/if}
    {#if form.notice !== null}
      <p class="notice" role="alert">{t.notices[form.notice]}</p>
    {/if}
  </form>
</section>
