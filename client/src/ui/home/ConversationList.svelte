<script lang="ts">
  // 会話の一覧(CNV-08〜10、CNV-12)。会話を開くボタンの並び、続きを読み込むボタン、読み込めなかったことの表示からなる。
  // 最後の送信の日時と、本文は、示さない(CNV-09)。
  import type { Chat, ListState } from '../../state/chat';
  import Identity from '../Identity.svelte';
  import type { Texts } from '../texts/texts';

  // openId は、開いている会話の識別子。
  let { chat, list, openId, t }: { chat: Chat; list: ListState; openId: string | null; t: Texts } = $props();
</script>

<section aria-labelledby="conversations">
  <h2 id="conversations">{t.conversationsHeading}</h2>
  {#if list.conversations.length > 0}
    <ul>
      {#each list.conversations as { conversationId, partner } (conversationId)}
        <li>
          <button
            type="button"
            aria-current={conversationId === openId ? 'true' : undefined}
            onclick={() => chat.openListed(conversationId)}
          >
            <Identity profile={partner} />
          </button>
        </li>
      {/each}
    </ul>
  {/if}
  {#if list.hasMore === true}
    <button type="button" disabled={list.loading} onclick={() => chat.loadMoreList()}>{t.loadMoreConversations}</button>
  {:else if list.hasMore === false}
    {#if list.conversations.length > 0}
      <p class="end">{t.noMoreConversations}</p>
    {:else if !list.failed}
      <!-- 1件分の取得が、完了しなかった間は、会話があるため、示さない。 -->
      <p class="end">{t.noConversations}</p>
    {/if}
  {/if}
  {#if list.failed}
    <p class="notice" role="alert">{t.conversationsIncomplete}</p>
    <button type="button" onclick={() => chat.retryList()}>{t.retry}</button>
  {/if}
</section>

<style>
  ul {
    padding: 0;
    list-style: none;
  }

  li {
    margin: 0.5rem 0;
  }

  li button {
    max-width: 100%;
    overflow-wrap: anywhere;
    text-align: start;
  }

  .end {
    color: #555;
    font-size: 0.875rem;
  }
</style>
