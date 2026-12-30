<script lang="ts">
  // ログイン済みの画面(AUTH-23)。ログインしている利用者、秘密の変更、相手の特定、開いている会話からなる。
  import { untrack } from 'svelte';

  import type { App, HomeScreen } from '../chat/app';
  import Conversation from './Conversation.svelte';
  import type { Texts } from './texts';

  let { app, screen, t }: { app: App; screen: HomeScreen; t: Texts } = $props();

  let chat = $derived(screen.chat);
  let view = $state.raw(untrack(() => screen.chat.getState()));
  $effect(() => {
    view = chat.getState();
    return chat.subscribe((next) => {
      view = next;
    });
  });

  function submit(event: SubmitEvent): void {
    event.preventDefault();
    chat.find();
  }

  let account = $derived(screen.account);
  let forms = $state.raw(untrack(() => screen.account.getState()));
  $effect(() => {
    forms = account.getState();
    return account.subscribe((next) => {
      forms = next;
    });
  });

  let change = $derived(forms.secretChange);
  function submitChange(event: SubmitEvent): void {
    event.preventDefault();
    account.changeSecret();
  }
</script>

<p class="me">{t.loggedInAs(screen.me)}</p>
<button type="button" disabled={screen.loggingOut} onclick={() => app.logout()}>{t.logout}</button>
{#if screen.notice !== null}
  <p class="notice" role="alert">{t.notices[screen.notice]}</p>
{/if}

<!-- 秘密の変更(AUTH-36)。 -->
<section aria-labelledby="change">
  <h2 id="change">{t.changeHeading}</h2>
  <form class="fields" onsubmit={submitChange}>
    <label>
      {t.currentSecret}
      <input
        type="password"
        autocomplete="current-password"
        value={change.current}
        readonly={change.busy}
        oninput={(event) => account.setSecretChange({ current: event.currentTarget.value })}
      />
    </label>
    <label>
      {t.replacementSecret}
      <input
        type="password"
        autocomplete="new-password"
        value={change.next}
        readonly={change.busy}
        oninput={(event) => account.setSecretChange({ next: event.currentTarget.value })}
      />
    </label>
    <button type="submit" disabled={change.busy}>{t.changeSecret}</button>
    {#if change.changed}
      <p role="status">{t.secretChanged}</p>
    {/if}
    {#if change.notice !== null}
      <p class="notice" role="alert">{t.notices[change.notice]}</p>
    {/if}
  </form>
</section>

<!-- 相手の特定(CNV-01)。 -->
<form class="fields find" onsubmit={submit}>
  <label>
    {t.partnerHandle}
    <input
      type="text"
      autocomplete="off"
      autocapitalize="off"
      spellcheck="false"
      value={view.handle}
      oninput={(event) => chat.setHandle(event.currentTarget.value)}
    />
  </label>
  <button type="submit" disabled={view.finding}>{t.find}</button>
  {#if view.findNotice !== null}
    <p class="notice" role="alert">{t.notices[view.findNotice]}</p>
  {/if}
</form>
{#if view.partner !== null}
  <p class="partner">{t.identity(view.partner)}</p>
  <button type="button" onclick={() => chat.openConversation()}>{t.openConversation}</button>
{/if}

{#if view.conversation !== null}
  <Conversation {chat} conversation={view.conversation} me={screen.me} {t} />
{/if}

<style>
  .me {
    font-weight: bold;
  }

  .find {
    margin-top: 1rem;
  }

  .partner {
    overflow-wrap: anywhere;
  }
</style>
