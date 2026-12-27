<script lang="ts">
  // 画面は、1つである。利用者を選ぶ部分、操作する利用者の表示、相手を選ぶ部分、会話からなる。
  // 状態を示し、利用者の操作を、状態と手順へ渡す(ADR-0002)。値は、文字として示す機能(テキストの式)だけで示す。
  import { untrack } from 'svelte';

  import type { Chat } from '../chat/chat';
  import Conversation from './Conversation.svelte';
  import { texts } from './texts';

  let { chat }: { chat: Chat } = $props();

  let view = $state.raw(untrack(() => chat.getState()));
  $effect(() => {
    view = chat.getState();
    return chat.subscribe((next) => {
      view = next;
    });
  });
</script>

<main>
  {#if view.actor === null}
    <!-- 利用者を選ぶ部分(仮実装、AUTH-02)。配信の接続が成り立つまで、ここにとどまる。 -->
    <section aria-labelledby="select-user">
      <h1 id="select-user">{texts.selectUser}</h1>
      <ul class="choices">
        {#each view.users as user (user.id)}
          <li>
            <button type="button" disabled={view.connecting} onclick={() => chat.selectUser(user.id)}>
              {user.name}
            </button>
          </li>
        {/each}
      </ul>
      {#if view.connecting}
        <p role="status">{texts.connecting}</p>
      {/if}
      {#if view.connectFailed}
        <p class="notice" role="alert">{texts.connectFailed}</p>
      {/if}
    </section>
  {:else}
    <p class="actor">{texts.actingAs(view.actor.name)}</p>

    <!-- 相手を選ぶ部分(仮実装、CNV-01)。 -->
    <section aria-labelledby="select-partner">
      <h2 id="select-partner">{texts.selectPartner}</h2>
      <ul class="choices">
        {#each view.partners as partner (partner.id)}
          <li>
            <button
              type="button"
              aria-pressed={view.conversation?.partner.id === partner.id}
              onclick={() => chat.openConversation(partner.id)}
            >
              {partner.name}
            </button>
          </li>
        {/each}
      </ul>
    </section>

    {#if view.conversation !== null}
      <Conversation {chat} conversation={view.conversation} users={view.users} />
    {/if}
  {/if}
</main>

<style>
  main {
    max-width: 40rem;
    margin: 0 auto;
    padding: 1rem;
    font-family: sans-serif;
  }

  h1,
  h2 {
    font-size: 1rem;
  }

  .choices {
    display: flex;
    gap: 0.5rem;
    padding: 0;
    list-style: none;
  }

  button[aria-pressed='true'] {
    font-weight: bold;
  }

  .actor {
    font-weight: bold;
  }

  .notice {
    color: #b00020;
  }
</style>
