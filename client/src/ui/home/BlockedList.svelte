<script lang="ts">
  // ブロックしている相手の一覧(BLK-10)。開く操作と、閉じる操作、相手ごとの解除(BLK-06)、続きを読み込むボタン、完了しなかったことの
  // 表示からなる。最初の取得が、完了しなかった場合は、開き直して、やり直す。
  import type { BlockedState, Chat } from '../../state/chat';
  import Identity from '../Identity.svelte';
  import type { Texts } from '../texts/texts';

  interface Props {
    chat: Chat;
    // blocked が null は、一覧を、開いていないことを表す。
    blocked: BlockedState | null;
    t: Texts;
  }

  let { chat, blocked, t }: Props = $props();
</script>

<section class="panel" aria-labelledby="blocked">
  <div class="heading">
    <h2 id="blocked">{t.blockedHeading}</h2>
    {#if blocked === null}
      <button type="button" onclick={() => chat.openBlocked()}>{t.openBlocked}</button>
    {:else}
      <button type="button" onclick={() => chat.closeBlocked()}>{t.closeBlocked}</button>
    {/if}
  </div>
  {#if blocked !== null}
    {#if blocked.notice !== null}
      <p class="notice" role="alert">{t.notices[blocked.notice]}</p>
    {/if}
    <div class="frame">
      {#if blocked.partners.length > 0}
        <ul>
          {#each blocked.partners as { partner, changing } (partner.id)}
            <li>
              <Identity profile={partner} />
              <button type="button" disabled={changing} onclick={() => chat.unblockListed(partner.id)}>{t.unblock}</button>
            </li>
          {/each}
        </ul>
      {/if}
      {#if blocked.hasMore === true}
        <button type="button" disabled={blocked.loading} onclick={() => chat.loadMoreBlocked()}>{t.loadMoreBlocked}</button>
      {:else if blocked.hasMore === false}
        <p class="muted">{blocked.partners.length > 0 ? t.noMoreBlocked : t.noBlocked}</p>
      {/if}
      {#if blocked.failed}
        <p class="notice" role="alert">{t.blockedIncomplete}</p>
      {/if}
    </div>
  {/if}
</section>

<style>
  section {
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
  }

  .heading,
  li {
    display: flex;
    flex-wrap: wrap;
    gap: 0.25rem 0.5rem;
    align-items: center;
    justify-content: space-between;
  }

  /* 一覧の枠。この中だけを、スクロールさせる。 */
  .frame {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 0.5rem;
    align-content: start;
    justify-items: start;
    max-height: 12rem;
    overflow-y: auto;
  }

  ul {
    width: 100%;
    margin: 0;
    padding: 0;
    list-style: none;
  }

  li {
    padding-block: 0.25rem;
  }
</style>
