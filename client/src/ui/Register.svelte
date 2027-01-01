<script lang="ts">
  // 登録を続ける画面(AUTH-11)。案内が無効であれば(AUTH-15)、入力を受け付けない。
  import type { App } from '../state/app';
  import type { RegisterScreen } from '../state/screens';
  import type { FieldReason } from '../state/types';
  import Field from './Field.svelte';
  import type { Texts } from './texts/texts';

  let { app, screen, t }: { app: App; screen: RegisterScreen; t: Texts } = $props();

  function reasonText(reason: FieldReason | undefined): string | undefined {
    return reason === undefined ? undefined : t.fieldReasons[reason];
  }

  function submit(event: SubmitEvent): void {
    event.preventDefault();
    app.completeRegistration();
  }
</script>

<section class="panel stack" aria-labelledby="register">
  <h1 id="register">{t.registerHeading}</h1>
  <form class="fields" onsubmit={submit}>
    <Field
      label={t.newHandle}
      kind="handle"
      autocomplete="off"
      rule={t.rules.handle}
      error={reasonText(screen.errors.handle)}
      value={screen.input.handle}
      readonly={screen.busy}
      disabled={screen.invalid}
      oninput={(handle) => app.setRegistration({ handle })}
    />
    <Field
      label={t.newDisplayName}
      autocomplete="off"
      rule={t.rules.displayName}
      error={reasonText(screen.errors.displayName)}
      value={screen.input.displayName}
      readonly={screen.busy}
      disabled={screen.invalid}
      oninput={(displayName) => app.setRegistration({ displayName })}
    />
    <Field
      label={t.newSecret}
      kind="secret"
      autocomplete="new-password"
      rule={t.rules.newSecret}
      error={reasonText(screen.errors.secret)}
      value={screen.input.secret}
      readonly={screen.busy}
      disabled={screen.invalid}
      oninput={(secret) => app.setRegistration({ secret })}
    />
    <button type="submit" disabled={screen.busy || screen.invalid}>{t.register}</button>
    {#if screen.notice !== null}
      <p class="notice" role="alert">{t.notices[screen.notice]}</p>
    {/if}
  </form>
</section>
