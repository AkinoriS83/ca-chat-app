<script lang="ts">
  // 開いている会話の、メッセージの並び(MSG-18)。遡るボタン(MSG-15)を含む。
  import { untrack } from 'svelte';

  import type { Chat, ConversationState } from '../../state/chat';
  import type { Profile } from '../../state/types';
  import type { Texts } from '../texts/texts';

  let { chat, conversation, me, t }: { chat: Chat; conversation: ConversationState; me: Profile; t: Texts } = $props();

  // 送信者の表示名(MSG-18)。参加者は、自分と、相手の2人である。
  function senderName(senderId: string): string {
    return senderId === me.id ? me.displayName : partner.displayName;
  }

  let messages = $derived(conversation.messages);
  let hasMore = $derived(conversation.hasMore);
  let sending = $derived(conversation.sending);
  let partner = $derived(conversation.partner);
  // 渡された me を、そのまま読むと、画面の状態の、ほかの部分が変わった時(接続が切れたことを示した時など)にも、下の、位置の処理が
  // 動く。枠の大きさが変わった後に測ることになり、下端が見えていたことを、見失う。
  let self = $derived(me);

  let frame: HTMLElement | undefined = $state();

  // --- 並びの位置。会話を開くと、部品が作り直され、下端から始まる。

  // Position は、更新の前の位置。下端が見えていたか、見えていたうちの、最も上のメッセージと、枠の上端からの距離である。
  type Position = { kind: 'bottom' } | { kind: 'message'; item: Element; top: number };

  let before: Position = { kind: 'bottom' };
  let wasSending = false;
  // atBottom は、最後に動いた後に、下端が見えていたか。枠の大きさが変わった時に使う。
  let atBottom = true;

  function showsBottom(element: HTMLElement): boolean {
    // 端数の差は、見えているとみなす。
    return element.scrollHeight - element.clientHeight - element.scrollTop < 2;
  }

  function measure(): Position {
    if (frame === undefined || showsBottom(frame)) return { kind: 'bottom' };
    const top = frame.getBoundingClientRect().top;
    const item = [...frame.querySelectorAll('li')].find((candidate) => candidate.getBoundingClientRect().bottom > top);
    return item === undefined ? { kind: 'bottom' } : { kind: 'message', item, top: item.getBoundingClientRect().top - top };
  }

  function restore(position: Position): void {
    if (frame === undefined) return;
    // 位置の基にしたメッセージが、除かれた場合(復帰で、遡っていたメッセージを保たない時。RCN-03)は、下端を示す。
    if (position.kind === 'bottom' || !position.item.isConnected) {
      frame.scrollTop = frame.scrollHeight;
    } else {
      const { item, top } = position;
      frame.scrollTop += item.getBoundingClientRect().top - frame.getBoundingClientRect().top - top;
    }
    atBottom = showsBottom(frame);
  }

  // 並びの高さを変えうるものが、変わった時だけ、測り、戻す。本文の入力では、行わない。
  function track(): void {
    void [messages, hasMore, sending, self, partner, t];
  }

  $effect.pre(() => {
    track();
    before = untrack(measure);
  });

  $effect(() => {
    track();
    // 自分の送信の完了は、待っている状態から、理由を示さずに終わったことで見分ける。
    const sent = wasSending && !sending && untrack(() => conversation.sendNotice) === null;
    wasSending = sending;
    untrack(() => restore(sent ? { kind: 'bottom' } : before));
  });

  // 枠の大きさが変わった時(編集を開いた時、知らせを示した時など)も、下端が見えていれば、見せ続ける。
  $effect(() => {
    if (frame === undefined) return;
    const observer = new ResizeObserver(() => {
      if (atBottom) restore({ kind: 'bottom' });
    });
    observer.observe(frame);
    return () => observer.disconnect();
  });
</script>

<div
  class="frame"
  bind:this={frame}
  onscroll={(event) => {
    atBottom = showsBottom(event.currentTarget);
  }}
>
  {#if messages.length > 0}
    {#if hasMore === true}
      <button type="button" disabled={conversation.loadingOlder} onclick={() => chat.loadOlder()}>
        {t.loadOlder}
      </button>
    {:else if hasMore === false}
      <p class="muted">{t.noOlder}</p>
    {/if}
    <ol aria-label={t.messages}>
      {#each messages as message (message.position)}
        <li class={{ mine: message.senderId === me.id }}>
          <p class="heading">
            <span class="sender">{senderName(message.senderId)}</span>
            <time class="muted" datetime={message.sentAt}>{t.dateTime(message.sentAt)}</time>
          </p>
          <!-- 本文は、文字としてだけ示し、改行を保つ(MSG-18)。 -->
          <p class="body">{message.body}</p>
        </li>
      {/each}
    </ol>
  {:else if !conversation.historyLost}
    <p class="muted">{t.noMessages}</p>
  {/if}
</div>

<style>
  /* 並びの枠。この中だけを、スクロールさせる。ブラウザが位置を保つ機能は、上の処理と、二重に動かさないために、止める。 */
  .frame {
    max-height: 60dvh;
    overflow-y: auto;
    overflow-anchor: none;
  }

  @media (min-width: 48rem) {
    .frame {
      flex: 1;
      min-height: 0;
      max-height: none;
    }
  }

  ol {
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
    margin: 0.5rem 0 0;
    padding: 0;
    list-style: none;
  }

  /* 相手のメッセージを、左に、自分のメッセージを、右に置く。 */
  li {
    align-self: start;
    max-width: 85%;
    padding: 0.5rem 0.75rem;
    border: 1px solid var(--line);
    border-radius: var(--radius);
  }

  .mine {
    align-self: end;
    border-color: transparent;
    background: var(--accent-soft);
  }

  .heading {
    font-size: 0.875rem;
  }

  .sender {
    font-weight: bold;
  }

  .body {
    white-space: pre-wrap;
  }
</style>
