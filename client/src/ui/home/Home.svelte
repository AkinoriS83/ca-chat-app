<script lang="ts">
  // ログイン済みの画面(AUTH-23)。部分の配置と、接続が切れていることの表示(RCN-01)だけを持つ。
  import type { App } from '../../state/app';
  import type { HomeScreen } from '../../state/screens';
  import type { Texts } from '../texts/texts';
  import { watch } from '../watch.svelte';
  import Account from './Account.svelte';
  import BlockedList from './BlockedList.svelte';
  import Conversation from './Conversation.svelte';
  import ConversationList from './ConversationList.svelte';
  import FindForm from './FindForm.svelte';

  let { app, screen, t }: { app: App; screen: HomeScreen; t: Texts } = $props();

  let chat = $derived(screen.chat);
  const watched = watch(() => chat.getState(), (listener) => chat.subscribe(listener));
  let view = $derived(watched.current);
</script>

<!-- 接続が切れている間も、操作を妨げない(RCN-07)。入力の対象を、移さない。 -->
{#if screen.disconnected}
  <p class="notice disconnected" role="status">{t.disconnected}</p>
{/if}
<Account {app} {screen} {t} />
<div class={['columns', view.blocked !== null && 'tall']}>
  <div class="side">
    <FindForm {chat} {view} {t} />
    <ConversationList {chat} list={view.list} conversation={view.conversation} {t} />
    <BlockedList {chat} blocked={view.blocked} {t} />
  </div>
  {#if view.conversation !== null}
    <!-- 会話を開くたびに、作り直す。同じ会話を開き直した場合も、最新のメッセージを見せるためである。 -->
    {#key view.conversation.generation}
      <Conversation {chat} conversation={view.conversation} me={screen.me} {t} />
    {/key}
  {/if}
</div>

<style>
  /* ページを動かしても、画面の上端に残す。1列の画面で、会話を見ている間も、切れていることが見えるためである(RCN-01)。
     動かしたページの、上端の1行分は、この表示に隠れる。 */
  .disconnected {
    position: sticky;
    top: 0;
    background: var(--ground);
  }

  /* 狭い画面では、1列にし、ページをスクロールさせる。一覧と、メッセージの並びの高さの上限は、それぞれの部品に置く。 */
  .columns,
  .side {
    display: flex;
    flex-direction: column;
    gap: 0.75rem;
    min-width: 0;
  }

  /* 広い画面では、2列にし、画面の残りの高さに収める。一覧と、メッセージの並びは、それぞれの枠の中でスクロールする。
     決めた高さより低くせず、収まらなければ、ページをスクロールさせる。編集と、ブロックしている相手の一覧を開いた時に、並びが
     つぶれないためである。後者は、開いている分だけ、高くする。
     幅の境は、ConversationList.svelte と Messages.svelte にもある。 */
  @media (min-width: 48rem) {
    .columns {
      display: grid;
      flex: 1 0 30rem;
      grid-template-rows: minmax(0, 1fr);
      grid-template-columns: 18rem minmax(0, 1fr);
      min-height: 0;
    }

    .columns.tall {
      flex-basis: 40rem;
    }

    .side {
      min-height: 0;
    }
  }
</style>
