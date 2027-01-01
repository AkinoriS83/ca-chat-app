<script lang="ts">
  // 開いている会話。相手の表示名と識別名(CNV-01)、メッセージの並び、入力欄と送信ボタン、完了しなかったことの表示からなる。
  import type { Chat, ConversationState } from '../../state/chat';
  import type { Profile } from '../../state/types';
  import type { Texts } from '../texts/texts';
  import Messages from './Messages.svelte';

  let { chat, conversation, me, t }: { chat: Chat; conversation: ConversationState; me: Profile; t: Texts } = $props();

  function submit(event: SubmitEvent): void {
    event.preventDefault();
    chat.send();
  }
</script>

<section class="conversation" aria-labelledby="conversation">
  <h2 id="conversation">{t.conversationWith(conversation.partner)}</h2>
  <p class="handle">@{conversation.partner.handle}</p>
  {#if conversation.notice !== null}
    <p class="notice" role="alert">{t.notices[conversation.notice]}</p>
  {/if}
  {#if conversation.historyLost}
    <p class="notice" role="alert">{t.historyLost}</p>
  {/if}

  {#if conversation.status === 'open'}
    <Messages {chat} {conversation} {me} {t} />

    <form onsubmit={submit}>
      <textarea
        aria-label={t.body}
        rows="3"
        value={conversation.draft}
        readonly={conversation.sending}
        oninput={(event) => chat.setDraft(event.currentTarget.value)}
      ></textarea>
      <button type="submit" disabled={conversation.sending}>{t.send}</button>
      {#if conversation.sendNotice !== null}
        <p class="notice" role="alert">{t.notices[conversation.sendNotice]}</p>
      {/if}
    </form>
  {/if}
</section>

<style>
  .conversation {
    border-top: 1px solid #ccc;
    margin-top: 1rem;
    padding-top: 1rem;
  }

  form {
    display: grid;
    gap: 0.5rem;
    margin-top: 1rem;
  }

  textarea {
    font: inherit;
  }

  button[type='submit'] {
    justify-self: start;
  }

  .notice {
    color: #b00020;
  }
</style>
