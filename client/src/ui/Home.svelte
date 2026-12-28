<script lang="ts">
  // ログイン済みの画面(AUTH-23)。ログインしている利用者、相手の特定、開いている会話からなる。
  import { untrack } from 'svelte';

  import type { App, HomeScreen } from '../chat/app';
  import Conversation from './Conversation.svelte';
  import { noticeText, texts } from './texts';

  let { app, screen }: { app: App; screen: HomeScreen } = $props();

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
</script>

<p class="me">{texts.loggedInAs(screen.me)}</p>
<button type="button" disabled={screen.loggingOut} onclick={() => app.logout()}>{texts.logout}</button>
{#if screen.notice !== null}
  <p class="notice" role="alert">{noticeText(screen.notice)}</p>
{/if}

<!-- 相手の特定(CNV-01)。 -->
<form class="fields find" onsubmit={submit}>
  <label>
    {texts.partnerHandle}
    <input
      type="text"
      autocomplete="off"
      autocapitalize="off"
      spellcheck="false"
      value={view.handle}
      oninput={(event) => chat.setHandle(event.currentTarget.value)}
    />
  </label>
  <button type="submit" disabled={view.finding}>{texts.find}</button>
  {#if view.findNotice !== null}
    <p class="notice" role="alert">{noticeText(view.findNotice)}</p>
  {/if}
</form>
{#if view.partner !== null}
  <p class="partner">{texts.identity(view.partner)}</p>
  <button type="button" onclick={() => chat.openConversation()}>{texts.openConversation}</button>
{/if}

{#if view.conversation !== null}
  <Conversation {chat} conversation={view.conversation} me={screen.me} />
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
