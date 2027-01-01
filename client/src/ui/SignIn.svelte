<script lang="ts">
  // ログインの画面(AUTH-23)。ログインを求める表示(AUTH-26)を兼ねる。申し込みの画面へ移る操作を持つ。
  import type { App } from '../state/app';
  import type { SignInScreen } from '../state/screens';
  import Field from './Field.svelte';
  import type { Texts } from './texts/texts';

  let { app, screen, t }: { app: App; screen: SignInScreen; t: Texts } = $props();

  const purposes = ['registration', 'reset'] as const;

  function submit(event: SubmitEvent): void {
    event.preventDefault();
    app.login();
  }
</script>

{#if screen.reason !== null}
  <p role="status">{t.signInReasons[screen.reason]}</p>
{/if}

<section class="panel stack" aria-labelledby="login">
  <h1 id="login">{t.loginHeading}</h1>
  <form class="fields" onsubmit={submit}>
    <Field
      label={t.contact}
      kind="contact"
      autocomplete="username"
      value={screen.login.contact}
      readonly={screen.login.busy}
      oninput={(contact) => app.setLogin({ contact })}
    />
    <Field
      label={t.secret}
      kind="secret"
      autocomplete="current-password"
      value={screen.login.secret}
      readonly={screen.login.busy}
      oninput={(secret) => app.setLogin({ secret })}
    />
    <button type="submit" disabled={screen.login.busy}>{t.login}</button>
    {#if screen.login.notice !== null}
      <p class="notice" role="alert">{t.notices[screen.login.notice]}</p>
    {/if}
  </form>
</section>

{#each purposes as purpose (purpose)}
  <div class="application">
    <p class="muted">{t.applications[purpose].lead}</p>
    <button type="button" disabled={screen.login.busy} onclick={() => app.openApplication(purpose)}>
      {t.applications[purpose].open}
    </button>
  </div>
{/each}

<style>
  .application {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem;
    align-items: center;
    justify-content: space-between;
  }
</style>
