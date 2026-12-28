<script lang="ts">
  // 開いている会話。遡るボタン、メッセージの並び、入力欄と送信ボタン、完了しなかったことの表示からなる。
  import type { Chat, ConversationState } from '../chat/chat';
  import type { Profile } from '../chat/types';
  import { formatSentAt } from './datetime';
  import { noticeText, texts } from './texts';

  let { chat, conversation, me }: { chat: Chat; conversation: ConversationState; me: Profile } = $props();

  // 送信者の表示名(MSG-18)。参加者は、自分と、相手の2人である。
  function senderName(senderId: string): string {
    return senderId === me.id ? me.displayName : conversation.partner.displayName;
  }

  function submit(event: SubmitEvent): void {
    event.preventDefault();
    chat.send();
  }
</script>

<section class="conversation">
  {#if conversation.notice !== null}
    <p class="notice" role="alert">{noticeText(conversation.notice)}</p>
  {/if}
  {#if conversation.historyLost}
    <p class="notice" role="alert">{texts.historyLost}</p>
  {/if}

  {#if conversation.status === 'open'}
    {#if conversation.messages.length > 0}
      {#if conversation.hasMore === true}
        <button type="button" disabled={conversation.loadingOlder} onclick={() => chat.loadOlder()}>
          {texts.loadOlder}
        </button>
      {:else if conversation.hasMore === false}
        <p class="end">{texts.noOlder}</p>
      {/if}
      <ol aria-label={texts.messages}>
        {#each conversation.messages as message (message.position)}
          <li>
            <span class="sender">{senderName(message.senderId)}</span>
            <time datetime={message.sentAt}>{formatSentAt(message.sentAt)}</time>
            <!-- 本文は、文字としてだけ示し、改行を保つ(MSG-18)。 -->
            <p class="body">{message.body}</p>
          </li>
        {/each}
      </ol>
    {:else if !conversation.historyLost}
      <p class="end">{texts.noMessages}</p>
    {/if}

    <form onsubmit={submit}>
      <textarea
        aria-label={texts.body}
        rows="3"
        value={conversation.draft}
        readonly={conversation.sending}
        oninput={(event) => chat.setDraft(event.currentTarget.value)}
      ></textarea>
      <button type="submit" disabled={conversation.sending}>{texts.send}</button>
      {#if conversation.sendNotice !== null}
        <p class="notice" role="alert">{noticeText(conversation.sendNotice)}</p>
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

  ol {
    padding: 0;
    list-style: none;
  }

  li {
    margin: 0.75rem 0;
  }

  .sender {
    font-weight: bold;
  }

  time,
  .end {
    color: #555;
    font-size: 0.875rem;
  }

  .body {
    margin: 0.25rem 0 0;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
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
