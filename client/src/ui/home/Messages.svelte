<script lang="ts">
  // 開いている会話の、メッセージの並び(MSG-18)。遡るボタン(MSG-15)を含む。
  import type { Chat, ConversationState } from '../../state/chat';
  import type { Profile } from '../../state/types';
  import type { Texts } from '../texts/texts';

  let { chat, conversation, me, t }: { chat: Chat; conversation: ConversationState; me: Profile; t: Texts } = $props();

  // 送信者の表示名(MSG-18)。参加者は、自分と、相手の2人である。
  function senderName(senderId: string): string {
    return senderId === me.id ? me.displayName : conversation.partner.displayName;
  }
</script>

{#if conversation.messages.length > 0}
  {#if conversation.hasMore === true}
    <button type="button" disabled={conversation.loadingOlder} onclick={() => chat.loadOlder()}>
      {t.loadOlder}
    </button>
  {:else if conversation.hasMore === false}
    <p class="end">{t.noOlder}</p>
  {/if}
  <ol aria-label={t.messages}>
    {#each conversation.messages as message (message.position)}
      <li>
        <span class="sender">{senderName(message.senderId)}</span>
        <time datetime={message.sentAt}>{t.dateTime(message.sentAt)}</time>
        <!-- 本文は、文字としてだけ示し、改行を保つ(MSG-18)。 -->
        <p class="body">{message.body}</p>
      </li>
    {/each}
  </ol>
{:else if !conversation.historyLost}
  <p class="end">{t.noMessages}</p>
{/if}

<style>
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
</style>
