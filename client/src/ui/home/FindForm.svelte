<script lang="ts">
  // 相手の特定(CNV-01)。
  import type { Chat, ChatState } from '../../state/chat';
  import Field from '../Field.svelte';
  import type { Texts } from '../texts/texts';

  let { chat, view, t }: { chat: Chat; view: ChatState; t: Texts } = $props();

  function submit(event: SubmitEvent): void {
    event.preventDefault();
    chat.find();
  }
</script>

<form class="fields find" onsubmit={submit}>
  <Field
    label={t.partnerHandle}
    kind="handle"
    autocomplete="off"
    value={view.handle}
    oninput={(handle) => chat.setHandle(handle)}
  />
  <button type="submit" disabled={view.finding}>{t.find}</button>
  {#if view.findNotice !== null}
    <p class="notice" role="alert">{t.notices[view.findNotice]}</p>
  {/if}
</form>
{#if view.partner !== null}
  <p class="partner">{t.identity(view.partner)}</p>
  <button type="button" onclick={() => chat.openConversation()}>{t.openConversation}</button>
{/if}

<style>
  .find {
    margin-top: 1rem;
  }

  .partner {
    overflow-wrap: anywhere;
  }
</style>
