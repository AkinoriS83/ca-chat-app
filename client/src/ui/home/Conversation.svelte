<script lang="ts">
  // 開いている会話。相手の表示名と識別名(CNV-01。識別名は、示されなかった場合を除く。CNV-08)、プレゼンス(PRES-05)、ブロックと解除の操作(BLK-01、
  // BLK-06、BLK-08)、メッセージの並び、入力欄と送信ボタン、完了しなかったことの表示からなる。
  import { untrack } from 'svelte';

  import type { Chat, ConversationState } from '../../state/chat';
  import type { Profile } from '../../state/types';
  import type { Texts } from '../texts/texts';
  import Messages from './Messages.svelte';
  import Presence from './Presence.svelte';

  let { chat, conversation, me, t }: { chat: Chat; conversation: ConversationState; me: Profile; t: Texts } = $props();

  let opened = $derived(conversation.status === 'open');
  let failed = $derived(conversation.status === 'failed');
  let section: HTMLElement | undefined = $state();
  let form: HTMLFormElement | undefined = $state();

  // 会話を開いた時は、本文の入力が見えるまで、履歴を取得できなかった時は、この部分が見えるまで、ページを動かす。
  // 1列の時は、会話が、一覧の下にあるためである。
  $effect(() => {
    if (opened) untrack(() => form?.scrollIntoView({ block: 'nearest' }));
    else if (failed) untrack(() => section?.scrollIntoView({ block: 'nearest' }));
  });

  function submit(event: SubmitEvent): void {
    event.preventDefault();
    chat.send();
  }
</script>

<section class="panel" aria-labelledby="conversation" bind:this={section}>
  <div>
    <h2 id="conversation">{t.conversationWith(conversation.partner)}</h2>
    <p class="muted">
      {#if conversation.partner.handle !== null}<span>@{conversation.partner.handle}</span>{/if}
      <Presence presence={conversation.presence} {t} />
    </p>
  </div>
  <div class="blocking">
    {#if conversation.blocking}
      <p role="status">{t.blockingPartner}</p>
      <button type="button" disabled={conversation.blockChanging} onclick={() => chat.unblock()}>{t.unblock}</button>
    {:else}
      <button type="button" disabled={conversation.blockChanging} onclick={() => chat.block()}>{t.block}</button>
    {/if}
    {#if conversation.blockNotice !== null}
      <p class="notice" role="alert">{t.notices[conversation.blockNotice]}</p>
    {/if}
  </div>
  {#if conversation.notice !== null}
    <p class="notice" role="alert">{t.notices[conversation.notice]}</p>
  {/if}
  {#if conversation.historyLost}
    <p class="notice" role="alert">{t.historyLost}</p>
  {/if}

  {#if opened}
    <Messages {chat} {conversation} {me} {t} />

    <form class="stack" bind:this={form} onsubmit={submit}>
      <textarea
        aria-label={t.body}
        rows="3"
        value={conversation.draft}
        readonly={conversation.sending}
        oninput={(event) => chat.setDraft(event.currentTarget.value)}
      ></textarea>
      <!-- ブロックしている相手には、送信の操作だけを止める。拒否された送信の本文を、解除の後に、そのまま送れるようにするためである。 -->
      <button type="submit" disabled={conversation.sending || conversation.blocking}>{t.send}</button>
      {#if conversation.sendNotice !== null}
        <p class="notice" role="alert">{t.notices[conversation.sendNotice]}</p>
      {/if}
    </form>
  {/if}
</section>

<style>
  /* メッセージの並びが、残りの高さを使う。 */
  section {
    display: flex;
    flex-direction: column;
    gap: 0.75rem;
    min-width: 0;
    min-height: 0;
    scroll-margin-bottom: 0.75rem;
  }

  .blocking {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem 0.75rem;
    align-items: center;
  }

  form {
    scroll-margin-bottom: 1.75rem;
  }

  textarea {
    display: block;
    resize: none;
  }
</style>
