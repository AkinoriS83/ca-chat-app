<script lang="ts">
  // 示す画面を、状態から選ぶ(ADR-0012)。状態を示し、利用者の操作を、状態と手順へ渡す(ADR-0002)。
  // 値は、文字として示す機能(テキストの式)だけで示す(AUTH-27、MSG-18)。
  import { untrack } from 'svelte';

  import type { App } from '../state/app';
  import type { DisplayLanguage } from '../state/language';
  import ConfirmContact from './ConfirmContact.svelte';
  import Home from './home/Home.svelte';
  import Register from './Register.svelte';
  import Reset from './Reset.svelte';
  import SignIn from './SignIn.svelte';
  import { languageChoices, textsFor } from './texts/texts';

  let { app, language }: { app: App; language: DisplayLanguage } = $props();

  let screen = $state.raw(untrack(() => app.getScreen()));
  $effect(() => {
    screen = app.getScreen();
    return app.subscribe((next) => {
      screen = next;
    });
  });

  // 表示言語が変わるたびに、文言の一覧を選び直す(ADR-0016)。画面の部品は、作り直さない。
  let current = $state.raw(untrack(() => language.get()));
  $effect(() => {
    current = language.get();
    return language.subscribe((next) => {
      current = next;
    });
  });
  let t = $derived(textsFor(current));

  // 画面の題と、画面が、どの言語で書かれているかの指定(LNG-05)。
  $effect(() => {
    document.title = t.title;
    document.documentElement.lang = current;
  });
</script>

<main>
  <!-- 表示言語を選ぶ部分。どの画面にも示すため、画面の種類による切り替えの外に置く(LNG-03)。 -->
  <div class="languages" role="group" aria-label={t.languageLabel}>
    {#each languageChoices as choice (choice.language)}
      <button
        type="button"
        lang={choice.language}
        aria-pressed={choice.language === current}
        onclick={() => language.choose(choice.language)}
      >
        {choice.name}
      </button>
    {/each}
  </div>

  {#if screen.kind === 'checking'}
    <p role="status">{t.checking}</p>
  {:else if screen.kind === 'incomplete'}
    <p class="notice" role="alert">{t.incomplete}</p>
    <button type="button" onclick={() => app.open()}>{t.retry}</button>
  {:else if screen.kind === 'signIn'}
    <SignIn {app} {screen} {t} />
  {:else if screen.kind === 'register'}
    <Register {app} {screen} {t} />
  {:else if screen.kind === 'reset'}
    <Reset {app} {screen} {t} />
  {:else if screen.kind === 'confirmContact'}
    <ConfirmContact {app} {screen} {t} />
  {:else}
    <Home {app} {screen} {t} />
  {/if}
</main>

<style>
  main {
    max-width: 40rem;
    margin: 0 auto;
    padding: 1rem;
    font-family: sans-serif;
  }

  .languages {
    display: flex;
    gap: 0.5rem;
    justify-content: flex-end;
  }

  .languages [aria-pressed='true'] {
    font-weight: bold;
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
