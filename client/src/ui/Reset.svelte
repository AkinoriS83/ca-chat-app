<script lang="ts">
  // 再設定を続ける画面(AUTH-30)。案内が無効であれば(AUTH-34)、入力を受け付けない。
  import type { App } from '../state/app';
  import type { ResetScreen } from '../state/screens';
  import Field from './Field.svelte';
  import type { Texts } from './texts/texts';

  let { app, screen, t }: { app: App; screen: ResetScreen; t: Texts } = $props();

  function submit(event: SubmitEvent): void {
    event.preventDefault();
    app.completeReset();
  }
</script>

<section class="panel stack" aria-labelledby="reset">
  <h1 id="reset">{t.resetHeading}</h1>
  <form class="fields" onsubmit={submit}>
    <Field
      label={t.replacementSecret}
      kind="secret"
      autocomplete="new-password"
      rule={t.rules.newSecret}
      value={screen.secret}
      readonly={screen.busy}
      disabled={screen.invalid}
      oninput={(secret) => app.setResetSecret(secret)}
    />
    <button type="submit" disabled={screen.busy || screen.invalid}>{t.completeReset}</button>
    {#if screen.notice !== null}
      <p class="notice" role="alert">{t.notices[screen.notice]}</p>
    {/if}
  </form>
</section>
