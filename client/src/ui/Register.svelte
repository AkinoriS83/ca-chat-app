<script lang="ts">
  // 登録を続ける画面(AUTH-11)。案内が無効であれば(AUTH-15)、入力を受け付けない。
  import type { App, RegisterScreen } from '../chat/app';
  import type { FieldReason } from '../chat/types';
  import { fieldReasonText, noticeText, texts } from './texts';

  let { app, screen }: { app: App; screen: RegisterScreen } = $props();

  function submit(event: SubmitEvent): void {
    event.preventDefault();
    app.completeRegistration();
  }
</script>

{#snippet reasonOf(id: string, reason: FieldReason | undefined)}
  {#if reason !== undefined}
    <p {id} class="notice" role="alert">{fieldReasonText(reason)}</p>
  {/if}
{/snippet}

<section aria-labelledby="register">
  <h1 id="register">{texts.registerHeading}</h1>
  <form class="fields" onsubmit={submit}>
    <label>
      {texts.newHandle}
      <input
        type="text"
        autocomplete="off"
        autocapitalize="off"
        spellcheck="false"
        value={screen.input.handle}
        readonly={screen.busy}
        disabled={screen.invalid}
        aria-invalid={screen.errors.handle !== undefined}
        aria-describedby="handle-reason"
        oninput={(event) => app.setRegistration({ handle: event.currentTarget.value })}
      />
    </label>
    {@render reasonOf('handle-reason', screen.errors.handle)}
    <label>
      {texts.newDisplayName}
      <input
        type="text"
        autocomplete="off"
        value={screen.input.displayName}
        readonly={screen.busy}
        disabled={screen.invalid}
        aria-invalid={screen.errors.displayName !== undefined}
        aria-describedby="display-name-reason"
        oninput={(event) => app.setRegistration({ displayName: event.currentTarget.value })}
      />
    </label>
    {@render reasonOf('display-name-reason', screen.errors.displayName)}
    <label>
      {texts.newSecret}
      <input
        type="password"
        autocomplete="new-password"
        value={screen.input.secret}
        readonly={screen.busy}
        disabled={screen.invalid}
        aria-invalid={screen.errors.secret !== undefined}
        aria-describedby="secret-reason"
        oninput={(event) => app.setRegistration({ secret: event.currentTarget.value })}
      />
    </label>
    {@render reasonOf('secret-reason', screen.errors.secret)}
    <button type="submit" disabled={screen.busy || screen.invalid}>{texts.register}</button>
    {#if screen.notice !== null}
      <p class="notice" role="alert">{noticeText(screen.notice)}</p>
    {/if}
  </form>
</section>
