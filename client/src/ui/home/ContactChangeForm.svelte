<script lang="ts">
  // 連絡先の変更の申し込み(AUTH-49)。現在の連絡先は、示さない。
  import type { Account, ContactEdit } from '../../state/account';
  import Field from '../Field.svelte';
  import type { Texts } from '../texts/texts';

  let { account, edit, t }: { account: Account; edit: ContactEdit; t: Texts } = $props();

  function submit(event: SubmitEvent): void {
    event.preventDefault();
    account.applyContactChange();
  }
</script>

<section class="stack" aria-labelledby="contact-change">
  <h2 id="contact-change">{t.contactChangeHeading}</h2>
  <form class="fields" onsubmit={submit}>
    <Field
      label={t.newContact}
      kind="contact"
      autocomplete="email"
      value={edit.contact}
      readonly={edit.busy}
      oninput={(contact) => account.setContactChange({ contact })}
    />
    <Field
      label={t.currentSecret}
      kind="secret"
      autocomplete="current-password"
      value={edit.current}
      readonly={edit.busy}
      oninput={(current) => account.setContactChange({ current })}
    />
    <button type="submit" disabled={edit.busy}>{t.applyContactChange}</button>
    {#if edit.accepted}
      <p role="status">{t.contactChangeAccepted}</p>
    {/if}
    {#if edit.notice !== null}
      <p class="notice" role="alert">{t.notices[edit.notice]}</p>
    {/if}
  </form>
</section>
