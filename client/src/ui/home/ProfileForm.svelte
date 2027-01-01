<script lang="ts">
  // プロフィールの編集(AUTH-43)。書き換えられていない間は、送信を受け付けない。
  import type { Account, ProfileForm } from '../../state/account';
  import type { FieldReason } from '../../state/types';
  import type { Texts } from '../texts/texts';

  let { account, form, t }: { account: Account; form: ProfileForm; t: Texts } = $props();

  function submit(event: SubmitEvent): void {
    event.preventDefault();
    account.editProfile();
  }
</script>

{#snippet reasonOf(id: string, reason: FieldReason | undefined)}
  {#if reason !== undefined}
    <p {id} class="notice" role="alert">{t.fieldReasons[reason]}</p>
  {/if}
{/snippet}

<section aria-labelledby="profile">
  <h2 id="profile">{t.profileHeading}</h2>
  <form class="fields" onsubmit={submit}>
    <label>
      {t.newHandle}
      <input
        type="text"
        autocomplete="off"
        autocapitalize="off"
        spellcheck="false"
        value={form.handle}
        readonly={form.busy}
        aria-invalid={form.errors.handle !== undefined}
        aria-describedby="profile-handle-reason"
        oninput={(event) => account.setProfile({ handle: event.currentTarget.value })}
      />
    </label>
    {@render reasonOf('profile-handle-reason', form.errors.handle)}
    <label>
      {t.newDisplayName}
      <input
        type="text"
        autocomplete="off"
        value={form.displayName}
        readonly={form.busy}
        aria-invalid={form.errors.displayName !== undefined}
        aria-describedby="profile-display-name-reason"
        oninput={(event) => account.setProfile({ displayName: event.currentTarget.value })}
      />
    </label>
    {@render reasonOf('profile-display-name-reason', form.errors.displayName)}
    <button type="submit" disabled={form.busy || !form.edited}>{t.editProfile}</button>
    {#if form.changed}
      <p role="status">{t.profileChanged}</p>
    {/if}
    {#if form.notice !== null}
      <p class="notice" role="alert">{t.notices[form.notice]}</p>
    {/if}
  </form>
</section>
