<script lang="ts">
  // ログインしている利用者(AUTH-23)、ログアウト(AUTH-25)、3つの編集を選ぶ操作と、選んだ編集。
  import type { EditKind } from '../../state/account';
  import type { App } from '../../state/app';
  import type { HomeScreen } from '../../state/screens';
  import Identity from '../Identity.svelte';
  import type { Texts } from '../texts/texts';
  import { watch } from '../watch.svelte';
  import ContactChangeForm from './ContactChangeForm.svelte';
  import ProfileForm from './ProfileForm.svelte';
  import SecretChangeForm from './SecretChangeForm.svelte';

  let { app, screen, t }: { app: App; screen: HomeScreen; t: Texts } = $props();

  const kinds: readonly EditKind[] = ['profile', 'secret', 'contact'];

  let account = $derived(screen.account);
  const watched = watch(() => account.getState(), (listener) => account.subscribe(listener));
  let edit = $derived(watched.current.edit);
  let busy = $derived(edit?.busy ?? false);
</script>

<section class="panel account" aria-labelledby="account">
  <div class="me">
    <h2 id="account" class="muted">{t.accountHeading}</h2>
    <p><Identity profile={screen.me} /></p>
  </div>
  <!-- 選ぶ操作は、選んでいるものも、消さずに、無効にする。位置を、変えないためである。 -->
  <div class="actions">
    {#each kinds as kind (kind)}
      <button
        type="button"
        class={{ selected: edit?.kind === kind }}
        disabled={busy || edit?.kind === kind}
        onclick={() => account.openEdit(kind)}
      >
        {t.openEdit[kind]}
      </button>
    {/each}
    <button type="button" disabled={screen.loggingOut} onclick={() => app.logout()}>{t.logout}</button>
  </div>
  {#if screen.notice !== null}
    <p class="notice message" role="alert">{t.notices[screen.notice]}</p>
  {/if}
  {#if screen.contactChanged}
    <p class="message" role="status">{t.contactChanged}</p>
  {/if}
</section>

{#if edit !== null}
  <div class="panel stack">
    <div class="form">
      {#if edit.kind === 'profile'}
        <ProfileForm {account} {edit} {t} />
      {:else if edit.kind === 'secret'}
        <SecretChangeForm {account} {edit} {t} />
      {:else}
        <ContactChangeForm {account} {edit} {t} />
      {/if}
    </div>
    <button type="button" disabled={busy} onclick={() => account.closeEdit()}>{t.closeEdit}</button>
  </div>
{/if}

<style>
  .account {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem 1rem;
    align-items: center;
    justify-content: space-between;
    padding-block: 0.75rem;
  }

  .me {
    min-width: 0;
  }

  h2 {
    font-weight: normal;
  }

  .actions {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem;
  }

  .selected {
    border-color: var(--accent);
    background: var(--accent-soft);
    color: var(--text);
  }

  .message {
    flex-basis: 100%;
  }

  .form {
    max-width: 28rem;
  }
</style>
