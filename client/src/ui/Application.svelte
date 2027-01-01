<script lang="ts">
  // 申し込みの画面。登録(AUTH-08)か、再設定(AUTH-28)を申し込む。ログインの画面へ、戻れる(AUTH-23)。
  import type { App } from '../state/app';
  import type { ApplicationScreen } from '../state/screens';
  import Field from './Field.svelte';
  import type { Texts } from './texts/texts';

  let { app, screen, t }: { app: App; screen: ApplicationScreen; t: Texts } = $props();

  let texts = $derived(t.applications[screen.purpose]);

  function submit(event: SubmitEvent): void {
    event.preventDefault();
    app.apply();
  }
</script>

<section class="panel stack" aria-labelledby="application">
  <h1 id="application">{texts.heading}</h1>
  <form class="fields" onsubmit={submit}>
    <Field
      label={t.contact}
      kind="contact"
      autocomplete="email"
      value={screen.contact}
      readonly={screen.busy}
      oninput={(contact) => app.setApplicationContact(contact)}
    />
    <button type="submit" disabled={screen.busy}>{texts.submit}</button>
    {#if screen.accepted}
      <p role="status">{texts.accepted}</p>
    {/if}
    {#if screen.notice !== null}
      <p class="notice" role="alert">{t.notices[screen.notice]}</p>
    {/if}
  </form>
</section>

<button type="button" disabled={screen.busy} onclick={() => app.returnToSignIn()}>{t.backToSignIn}</button>
