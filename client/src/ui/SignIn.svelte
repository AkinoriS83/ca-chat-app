<script lang="ts">
  // ログインと、登録の申し込みの画面(AUTH-23)。再設定の申し込み(AUTH-28)の部分を含む。ログインを求める表示(AUTH-26)を兼ねる。
  import type { App } from '../state/app';
  import type { SignInScreen } from '../state/screens';
  import type { Texts } from './texts/texts';

  let { app, screen, t }: { app: App; screen: SignInScreen; t: Texts } = $props();

  function submitLogin(event: SubmitEvent): void {
    event.preventDefault();
    app.login();
  }

  function submitApplication(event: SubmitEvent): void {
    event.preventDefault();
    app.apply();
  }

  function submitReset(event: SubmitEvent): void {
    event.preventDefault();
    app.applyReset();
  }
</script>

{#if screen.reason !== null}
  <p role="status">{t.signInReasons[screen.reason]}</p>
{/if}

<!-- メールアドレスの入力欄は、文字の入力欄とする。ブラウザの検証に、止めさせないためである。正は、サーバーである。 -->
<section aria-labelledby="login">
  <h1 id="login">{t.loginHeading}</h1>
  <form class="fields" onsubmit={submitLogin}>
    <label>
      {t.contact}
      <input
        type="text"
        inputmode="email"
        autocomplete="username"
        autocapitalize="off"
        spellcheck="false"
        value={screen.login.contact}
        readonly={screen.login.busy}
        oninput={(event) => app.setLogin({ contact: event.currentTarget.value })}
      />
    </label>
    <label>
      {t.secret}
      <input
        type="password"
        autocomplete="current-password"
        value={screen.login.secret}
        readonly={screen.login.busy}
        oninput={(event) => app.setLogin({ secret: event.currentTarget.value })}
      />
    </label>
    <button type="submit" disabled={screen.login.busy}>{t.login}</button>
    {#if screen.login.notice !== null}
      <p class="notice" role="alert">{t.notices[screen.login.notice]}</p>
    {/if}
  </form>
</section>

<section aria-labelledby="application">
  <h2 id="application">{t.applicationHeading}</h2>
  <form class="fields" onsubmit={submitApplication}>
    <label>
      {t.contact}
      <input
        type="text"
        inputmode="email"
        autocomplete="email"
        autocapitalize="off"
        spellcheck="false"
        value={screen.application.contact}
        readonly={screen.application.busy}
        oninput={(event) => app.setApplicationContact(event.currentTarget.value)}
      />
    </label>
    <button type="submit" disabled={screen.application.busy}>{t.apply}</button>
    {#if screen.application.accepted}
      <p role="status">{t.accepted}</p>
    {/if}
    {#if screen.application.notice !== null}
      <p class="notice" role="alert">{t.notices[screen.application.notice]}</p>
    {/if}
  </form>
</section>

<section aria-labelledby="reset-application">
  <h2 id="reset-application">{t.resetApplicationHeading}</h2>
  <form class="fields" onsubmit={submitReset}>
    <label>
      {t.contact}
      <input
        type="text"
        inputmode="email"
        autocomplete="email"
        autocapitalize="off"
        spellcheck="false"
        value={screen.resetApplication.contact}
        readonly={screen.resetApplication.busy}
        oninput={(event) => app.setResetContact(event.currentTarget.value)}
      />
    </label>
    <button type="submit" disabled={screen.resetApplication.busy}>{t.applyReset}</button>
    {#if screen.resetApplication.accepted}
      <p role="status">{t.resetAccepted}</p>
    {/if}
    {#if screen.resetApplication.notice !== null}
      <p class="notice" role="alert">{t.notices[screen.resetApplication.notice]}</p>
    {/if}
  </form>
</section>
