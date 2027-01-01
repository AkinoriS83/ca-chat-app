<script lang="ts">
  // 示す画面を、状態から選ぶ(ADR-0012)。状態を示し、利用者の操作を、状態と手順へ渡す(ADR-0002)。
  // 値は、文字として示す機能(テキストの式)だけで示す(AUTH-27、MSG-18)。
  import './app.css';

  import type { App } from '../state/app';
  import type { DisplayLanguage } from '../state/language';
  import Application from './Application.svelte';
  import ConfirmContact from './ConfirmContact.svelte';
  import Home from './home/Home.svelte';
  import Register from './Register.svelte';
  import Reset from './Reset.svelte';
  import SignIn from './SignIn.svelte';
  import { languageChoices, textsFor } from './texts/texts';
  import { watch } from './watch.svelte';

  let { app, language }: { app: App; language: DisplayLanguage } = $props();

  const watchedScreen = watch(() => app.getScreen(), (listener) => app.subscribe(listener));
  let screen = $derived(watchedScreen.current);

  // 表示言語が変わるたびに、文言の一覧を選び直す(ADR-0016)。画面の部品は、作り直さない。
  const watchedLanguage = watch(() => language.get(), (listener) => language.subscribe(listener));
  let current = $derived(watchedLanguage.current);
  let t = $derived(textsFor(current));

  // 画面の題と、画面が、どの言語で書かれているかの指定(LNG-05)。
  $effect(() => {
    document.title = t.title;
    document.documentElement.lang = current;
  });
</script>

<div class="app">
  <!-- 題と、表示言語を選ぶ部分。どの画面にも示すため、画面の種類による切り替えの外に置く(LNG-03)。 -->
  <header>
    <p class="title">{t.title}</p>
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
  </header>

  {#if screen.kind === 'home'}
    <main class="wide"><Home {app} {screen} {t} /></main>
  {:else}
    <main class="narrow stack">
      {#if screen.kind === 'checking'}
        <p role="status">{t.checking}</p>
      {:else if screen.kind === 'incomplete'}
        <p class="notice" role="alert">{t.incomplete}</p>
        <button type="button" onclick={() => app.open()}>{t.retry}</button>
      {:else if screen.kind === 'signIn'}
        <SignIn {app} {screen} {t} />
      {:else if screen.kind === 'application'}
        <Application {app} {screen} {t} />
      {:else if screen.kind === 'register'}
        <Register {app} {screen} {t} />
      {:else if screen.kind === 'reset'}
        <Reset {app} {screen} {t} />
      {:else}
        <ConfirmContact {app} {screen} {t} />
      {/if}
    </main>
  {/if}
</div>

<style>
  /* ログイン済みの画面が、残りの高さを使えるように、画面の高さの、縦の並びにする。 */
  .app {
    display: flex;
    flex-direction: column;
    gap: 0.75rem;
    min-height: 100dvh;
    padding: 0.75rem;
  }

  header {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem;
    align-items: center;
    justify-content: space-between;
    width: 100%;
    max-width: 72rem;
    margin: 0 auto;
  }

  .title {
    font-size: 1.125rem;
    font-weight: bold;
  }

  .languages {
    display: flex;
    gap: 0.25rem;
  }

  .languages button {
    padding: 0.125rem 0.625rem;
    font-size: 0.875rem;
  }

  .languages [aria-pressed='true'] {
    border-color: var(--accent);
    background: var(--accent-soft);
    font-weight: bold;
  }

  main {
    width: 100%;
    margin: 0 auto;
  }

  .narrow {
    max-width: 28rem;
    padding-top: 1rem;
  }

  .wide {
    display: flex;
    flex: 1 0 auto;
    flex-direction: column;
    gap: 0.75rem;
    max-width: 72rem;
  }
</style>
