<script lang="ts">
  // 会話の一覧(CNV-08〜10、CNV-12)。会話を開くボタンの並び、続きを読み込むボタン、読み込めなかったことの表示からなる。
  // 最後の送信の日時と、本文は、示さない(CNV-09)。
  import { untrack } from 'svelte';

  import type { Chat, ConversationState, ListState } from '../../state/chat';
  import Identity from '../Identity.svelte';
  import type { Texts } from '../texts/texts';
  import Presence from './Presence.svelte';

  interface Props {
    chat: Chat;
    list: ListState;
    // conversation は、開いている会話。
    conversation: ConversationState | null;
    t: Texts;
  }

  let { chat, list, conversation, t }: Props = $props();

  let openId = $derived(conversation?.conversationId ?? null);
  let generation = $derived(conversation?.generation ?? null);
  let listed = $derived(openId !== null && list.conversations.some((item) => item.conversationId === openId));

  let frame: HTMLElement | undefined = $state();

  // 会話を開いた時と、開いている会話が、一覧に加わった時に、その会話を、見える位置に示す。並びが変わっただけでは、動かさない。
  $effect(() => {
    if (generation !== null && listed) untrack(reveal);
  });

  // reveal は、一覧の枠だけを、要る分、動かす。scrollIntoView は、ページも動かすため、使わない。キー入力の対象は、移さない。
  function reveal(): void {
    const current = frame?.querySelector('[aria-current]');
    if (frame === undefined || !current) return;
    const outer = frame.getBoundingClientRect();
    const inner = current.getBoundingClientRect();
    if (inner.top < outer.top) frame.scrollTop -= outer.top - inner.top;
    else if (inner.bottom > outer.bottom) frame.scrollTop += inner.bottom - outer.bottom;
  }
</script>

<section class="panel" aria-labelledby="conversations">
  <h2 id="conversations">{t.conversationsHeading}</h2>
  <div class="frame" bind:this={frame}>
    {#if list.conversations.length > 0}
      <ul>
        {#each list.conversations as { conversationId, partner, presence } (conversationId)}
          <li>
            <button
              type="button"
              aria-current={conversationId === openId ? 'true' : undefined}
              onclick={() => chat.openListed(conversationId)}
            >
              <Identity profile={partner} />
              <Presence {presence} {t} />
            </button>
          </li>
        {/each}
      </ul>
    {/if}
    {#if list.hasMore === true}
      <button type="button" disabled={list.loading} onclick={() => chat.loadMoreList()}>{t.loadMoreConversations}</button>
    {:else if list.hasMore === false}
      {#if list.conversations.length > 0}
        <p class="muted">{t.noMoreConversations}</p>
      {:else if !list.failed}
        <!-- 1件分の取得が、完了しなかった間は、会話があるため、示さない。 -->
        <p class="muted">{t.noConversations}</p>
      {/if}
    {/if}
    {#if list.failed}
      <p class="notice" role="alert">{t.conversationsIncomplete}</p>
      <button type="button" onclick={() => chat.retryList()}>{t.retry}</button>
    {/if}
  </div>
</section>

<style>
  section {
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
    min-height: 0;
  }

  /* 一覧の枠。この中だけを、スクロールさせる。 */
  .frame {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 0.5rem;
    align-content: start;
    justify-items: start;
    max-height: 16rem;
    overflow-y: auto;
  }

  @media (min-width: 48rem) {
    section {
      flex: 1;
    }

    .frame {
      flex: 1;
      max-height: none;
    }
  }

  ul {
    width: 100%;
    margin: 0;
    padding: 0;
    list-style: none;
  }

  li button {
    width: 100%;
    padding: 0.5rem 0.75rem;
    border: 0;
    border-left: 0.25rem solid transparent;
    border-radius: 0;
    text-align: start;
  }

  /* 枠の端で切れないように、内側に示す。 */
  li button:focus-visible {
    outline-offset: -2px;
  }

  /* 開いている会話。色だけに拠らず、左端の線でも示す。 */
  li button[aria-current],
  li button[aria-current]:hover {
    border-left-color: var(--accent);
    background: var(--accent-soft);
  }
</style>
