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

<section aria-labelledby="account">
  <h2 id="account">{t.accountHeading}</h2>
  <p class="me"><Identity profile={screen.me} /></p>
  <!-- 選ぶ操作は、選んでいるものも、消さずに、無効にする。位置を、変えないためである。 -->
  <div class="actions">
    {#each kinds as kind (kind)}
      <button type="button" disabled={busy || edit?.kind === kind} onclick={() => account.openEdit(kind)}>
        {t.openEdit[kind]}
      </button>
    {/each}
    <button type="button" disabled={screen.loggingOut} onclick={() => app.logout()}>{t.logout}</button>
  </div>
  {#if screen.notice !== null}
    <p class="notice" role="alert">{t.notices[screen.notice]}</p>
  {/if}
  {#if screen.contactChanged}
    <p role="status">{t.contactChanged}</p>
  {/if}
</section>

{#if edit !== null}
  <div class="edit">
    {#if edit.kind === 'profile'}
      <ProfileForm {account} {edit} {t} />
    {:else if edit.kind === 'secret'}
      <SecretChangeForm {account} {edit} {t} />
    {:else}
      <ContactChangeForm {account} {edit} {t} />
    {/if}
    <button type="button" disabled={busy} onclick={() => account.closeEdit()}>{t.closeEdit}</button>
  </div>
{/if}

<style>
  .actions {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem;
  }
</style>
