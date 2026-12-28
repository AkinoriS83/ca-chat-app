<script lang="ts">
  // ログインと、登録の申し込みの画面(AUTH-23)。ログインを求める表示(AUTH-26)を兼ねる。
  import type { App, SignInScreen } from '../chat/app';
  import { noticeText, signInReasonText, texts } from './texts';

  let { app, screen }: { app: App; screen: SignInScreen } = $props();

  function submitLogin(event: SubmitEvent): void {
    event.preventDefault();
    app.login();
  }

  function submitApplication(event: SubmitEvent): void {
    event.preventDefault();
    app.apply();
  }
</script>

{#if screen.reason !== null}
  <p role="status">{signInReasonText(screen.reason)}</p>
{/if}

<!-- メールアドレスの入力欄は、文字の入力欄とする。ブラウザの検証に、止めさせないためである。正は、サーバーである。 -->
<section aria-labelledby="login">
  <h1 id="login">{texts.loginHeading}</h1>
  <form class="fields" onsubmit={submitLogin}>
    <label>
      {texts.contact}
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
      {texts.secret}
      <input
        type="password"
        autocomplete="current-password"
        value={screen.login.secret}
        readonly={screen.login.busy}
        oninput={(event) => app.setLogin({ secret: event.currentTarget.value })}
      />
    </label>
    <button type="submit" disabled={screen.login.busy}>{texts.login}</button>
    {#if screen.login.notice !== null}
      <p class="notice" role="alert">{noticeText(screen.login.notice)}</p>
    {/if}
  </form>
</section>

<section aria-labelledby="application">
  <h2 id="application">{texts.applicationHeading}</h2>
  <form class="fields" onsubmit={submitApplication}>
    <label>
      {texts.contact}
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
    <button type="submit" disabled={screen.application.busy}>{texts.apply}</button>
    {#if screen.application.accepted}
      <p role="status">{texts.accepted}</p>
    {/if}
    {#if screen.application.notice !== null}
      <p class="notice" role="alert">{noticeText(screen.application.notice)}</p>
    {/if}
  </form>
</section>
