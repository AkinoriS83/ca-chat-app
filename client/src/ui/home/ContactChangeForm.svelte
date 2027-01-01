<script lang="ts">
  // 連絡先の変更の申し込み(AUTH-49)。現在の連絡先は、示さない。
  import type { Account, ContactChangeForm } from '../../state/account';
  import Field from '../Field.svelte';
  import type { Texts } from '../texts/texts';

  let { account, form, t }: { account: Account; form: ContactChangeForm; t: Texts } = $props();

  function submit(event: SubmitEvent): void {
    event.preventDefault();
    account.applyContactChange();
  }
</script>

<section aria-labelledby="contact-change">
  <h2 id="contact-change">{t.contactChangeHeading}</h2>
  <form class="fields" onsubmit={submit}>
    <Field
      label={t.newContact}
      kind="contact"
      autocomplete="email"
      value={form.contact}
      readonly={form.busy}
      oninput={(contact) => account.setContactChange({ contact })}
    />
    <Field
      label={t.currentSecret}
      kind="secret"
      autocomplete="current-password"
      value={form.current}
      readonly={form.busy}
      oninput={(current) => account.setContactChange({ current })}
    />
    <button type="submit" disabled={form.busy}>{t.applyContactChange}</button>
    {#if form.accepted}
      <p role="status">{t.contactChangeAccepted}</p>
    {/if}
    {#if form.notice !== null}
      <p class="notice" role="alert">{t.notices[form.notice]}</p>
    {/if}
  </form>
</section>
