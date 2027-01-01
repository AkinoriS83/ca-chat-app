<script lang="ts">
  // 秘密の変更(AUTH-36)。
  import type { Account, SecretChangeForm } from '../../state/account';
  import Field from '../Field.svelte';
  import type { Texts } from '../texts/texts';

  let { account, form, t }: { account: Account; form: SecretChangeForm; t: Texts } = $props();

  function submit(event: SubmitEvent): void {
    event.preventDefault();
    account.changeSecret();
  }
</script>

<section aria-labelledby="change">
  <h2 id="change">{t.changeHeading}</h2>
  <form class="fields" onsubmit={submit}>
    <Field
      label={t.currentSecret}
      kind="secret"
      autocomplete="current-password"
      value={form.current}
      readonly={form.busy}
      oninput={(current) => account.setSecretChange({ current })}
    />
    <Field
      label={t.replacementSecret}
      kind="secret"
      autocomplete="new-password"
      rule={t.rules.newSecret}
      value={form.next}
      readonly={form.busy}
      oninput={(next) => account.setSecretChange({ next })}
    />
    <button type="submit" disabled={form.busy}>{t.changeSecret}</button>
    {#if form.changed}
      <p role="status">{t.secretChanged}</p>
    {/if}
    {#if form.notice !== null}
      <p class="notice" role="alert">{t.notices[form.notice]}</p>
    {/if}
  </form>
</section>
