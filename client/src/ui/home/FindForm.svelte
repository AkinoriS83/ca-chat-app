<script lang="ts">
  // 相手の特定(CNV-01)。識別名を入力して、会話を開く。
  import type { Chat, ChatState } from '../../state/chat';
  import Field from '../Field.svelte';
  import type { Texts } from '../texts/texts';

  let { chat, view, t }: { chat: Chat; view: ChatState; t: Texts } = $props();

  function submit(event: SubmitEvent): void {
    event.preventDefault();
    chat.find();
  }
</script>

<section class="panel stack" aria-labelledby="find">
  <h2 id="find">{t.findHeading}</h2>
  <form class="fields" onsubmit={submit}>
    <Field
      label={t.partnerHandle}
      kind="handle"
      autocomplete="off"
      value={view.handle}
      oninput={(handle) => chat.setHandle(handle)}
    />
    <button type="submit" disabled={view.finding}>{t.openConversation}</button>
    {#if view.findNotice !== null}
      <p class="notice" role="alert">{t.notices[view.findNotice]}</p>
    {/if}
  </form>
</section>
