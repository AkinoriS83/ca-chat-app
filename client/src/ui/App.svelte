<script lang="ts">
  // 示す画面を、状態から選ぶ(ADR-0012)。状態を示し、利用者の操作を、状態と手順へ渡す(ADR-0002)。
  // 値は、文字として示す機能(テキストの式)だけで示す(AUTH-27、MSG-18)。
  import { untrack } from 'svelte';

  import type { App } from '../chat/app';
  import Home from './Home.svelte';
  import Register from './Register.svelte';
  import SignIn from './SignIn.svelte';
  import { texts } from './texts';

  let { app }: { app: App } = $props();

  let screen = $state.raw(untrack(() => app.getScreen()));
  $effect(() => {
    screen = app.getScreen();
    return app.subscribe((next) => {
      screen = next;
    });
  });
</script>

<main>
  {#if screen.kind === 'checking'}
    <p role="status">{texts.checking}</p>
  {:else if screen.kind === 'incomplete'}
    <p class="notice" role="alert">{texts.incomplete}</p>
    <button type="button" onclick={() => app.open()}>{texts.retry}</button>
  {:else if screen.kind === 'signIn'}
    <SignIn {app} {screen} />
  {:else if screen.kind === 'register'}
    <Register {app} {screen} />
  {:else}
    <Home {app} {screen} />
  {/if}
</main>

<style>
  main {
    max-width: 40rem;
    margin: 0 auto;
    padding: 1rem;
    font-family: sans-serif;
  }

  /* 画面に共通の見た目。それぞれの画面の部品にも、当てる。 */
  main :global(h1),
  main :global(h2) {
    font-size: 1rem;
  }

  main :global(.fields) {
    display: grid;
    gap: 0.5rem;
    justify-items: start;
  }

  main :global(.fields label) {
    display: grid;
    gap: 0.25rem;
  }

  main :global(.notice) {
    color: #b00020;
  }
</style>
