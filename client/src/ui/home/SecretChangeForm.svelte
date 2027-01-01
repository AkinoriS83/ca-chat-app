<script lang="ts">
  // 秘密の変更(AUTH-36)。
  import type { Account, SecretEdit } from '../../state/account';
  import Field from '../Field.svelte';
  import type { Texts } from '../texts/texts';

  let { account, edit, t }: { account: Account; edit: SecretEdit; t: Texts } = $props();

  function submit(event: SubmitEvent): void {
    event.preventDefault();
    account.changeSecret();
  }
</script>

<section class="stack" aria-labelledby="change">
  <h2 id="change">{t.changeHeading}</h2>
  <form class="fields" onsubmit={submit}>
    <Field
      label={t.currentSecret}
      kind="secret"
      autocomplete="current-password"
      value={edit.current}
      readonly={edit.busy}
      oninput={(current) => account.setSecretChange({ current })}
    />
    <Field
      label={t.replacementSecret}
      kind="secret"
      autocomplete="new-password"
      rule={t.rules.newSecret}
      value={edit.next}
      readonly={edit.busy}
      oninput={(next) => account.setSecretChange({ next })}
    />
    <button type="submit" disabled={edit.busy}>{t.changeSecret}</button>
    {#if edit.changed}
      <p role="status">{t.secretChanged}</p>
    {/if}
    {#if edit.notice !== null}
      <p class="notice" role="alert">{t.notices[edit.notice]}</p>
    {/if}
  </form>
</section>
